package matomo_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/nluecke/grafana-matomo-datasource/pkg/matomo"
	"github.com/nluecke/grafana-matomo-datasource/pkg/matomo/matomotest"
)

func newClient(s *matomotest.Server, key string) *matomo.Client {
	return matomo.NewClient(s.URL+"/", key, s.Client(), matomo.Options{MaxRetries: 2})
}

func TestCallSendsTokenOnlyInPostBody(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.OnJSON("API.getMatomoVersion", `{"value":"5.14.2"}`)

	v, err := newClient(s, matomotest.Key).Version(context.Background())
	if err != nil || v != "5.14.2" {
		t.Fatalf("Version = %q, %v", v, err)
	}
	reqs := s.Requests()
	if len(reqs) != 1 {
		t.Fatalf("want 1 request, got %d", len(reqs))
	}
	r := reqs[0]
	if r.Method != http.MethodPost {
		t.Errorf("method %s, want POST", r.Method)
	}
	if strings.Contains(r.RawQuery, matomotest.Key) || r.RawQuery != "" {
		t.Errorf("query string must be empty, got %q", r.RawQuery)
	}
	for k, want := range map[string]string{
		"module": "API", "method": "API.getMatomoVersion", "format": "JSON",
		"format_metrics": "0", "language": "en", "token_auth": matomotest.Key,
	} {
		if got := r.Form.Get(k); got != want {
			t.Errorf("%s = %q, want %q", k, got, want)
		}
	}
}

func TestErrorResultWithHTTP200(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.OnJSON("VisitsSummary.get", `{"result":"error","message":"The period 'hour' is not supported."}`)

	err := newClient(s, matomotest.Key).Call(context.Background(), "VisitsSummary.get", matomo.Params("idSite", "1", "period", "hour"), nil)
	var apiErr *matomo.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 200 || !strings.Contains(apiErr.Message, "hour") {
		t.Fatalf("want APIError 200 with message, got %v", err)
	}
}

func TestSuccessBodyWithResultFieldIsNotAnError(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	// e.g. Annotations.delete answers {"result":"success"}; rows may also carry a "result" label.
	s.OnJSON("VisitsSummary.get", `{"result":"success","message":"ok"}`)
	if err := newClient(s, matomotest.Key).Call(context.Background(), "VisitsSummary.get", nil, nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestWrongToken(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	_, err := newClient(s, "ffffffffffffffffffffffffffffffff").Version(context.Background())
	var apiErr *matomo.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusUnauthorized {
		t.Fatalf("want 401 APIError, got %v", err)
	}
	if len(s.Requests()) != 1 {
		t.Errorf("401 must not be retried, got %d requests", len(s.Requests()))
	}
}

func TestHTMLResponses(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.On("API.getMatomoVersion", matomotest.Response{
		ContentType: "text/html; charset=utf-8",
		Body:        `<html><script>window.piwik = {installation: true};</script></html>`,
	})
	_, err := newClient(s, matomotest.Key).Version(context.Background())
	var ur *matomo.UnexpectedResponseError
	if !errors.As(err, &ur) || !ur.Installer {
		t.Fatalf("want installer UnexpectedResponseError, got %v", err)
	}

	// wrong sub path → Apache 404 page
	c := matomo.NewClient(s.URL+"/matomo/", matomotest.Key, s.Client())
	_, err = c.Version(context.Background())
	if !errors.As(err, &ur) || ur.Installer || ur.StatusCode != http.StatusNotFound {
		t.Fatalf("want 404 UnexpectedResponseError, got %v", err)
	}
}

func TestRetryOn429And503(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.On("API.getMatomoVersion",
		matomotest.Response{Status: http.StatusTooManyRequests, ContentType: "text/html", Body: "<html>slow down</html>"},
		matomotest.Response{Status: http.StatusServiceUnavailable, Body: `{"result":"error","message":"maintenance"}`},
		matomotest.Response{Body: `{"value":"6.1.0"}`},
	)
	c := newClient(s, matomotest.Key)
	start := time.Now()
	v, err := c.Version(context.Background())
	if err != nil || v != "6.1.0" {
		t.Fatalf("Version = %q, %v", v, err)
	}
	if n := len(s.Requests()); n != 3 {
		t.Errorf("want 3 requests, got %d", n)
	}
	if time.Since(start) < 1*time.Second { // 500 ms + 1 s backoff
		t.Errorf("expected backoff between retries")
	}
}

func TestNoRetryOn500(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.On("API.getMatomoVersion", matomotest.Response{Status: 500, Body: `{"result":"error","message":"boom"}`})
	_, err := newClient(s, matomotest.Key).Version(context.Background())
	if err == nil || len(s.Requests()) != 1 {
		t.Fatalf("want one failed request, got %v after %d requests", err, len(s.Requests()))
	}
}

func TestAllowlistBlocksBeforeSending(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	err := newClient(s, matomotest.Key).Call(context.Background(), "Annotations.add", matomo.Params("idSite", "1"), nil)
	if !errors.Is(err, matomo.ErrNotAllowed) {
		t.Fatalf("want ErrNotAllowed, got %v", err)
	}
	if len(s.Requests()) != 0 {
		t.Fatalf("blocked call must not reach Matomo")
	}
}

func TestSitesAndAdminIDsAcceptStringsAndNumbers(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.OnJSON("SitesManager.getSitesWithAtLeastViewAccess",
		`[{"idsite":1,"name":"Demo Shop","timezone":"Europe/Berlin","currency":"EUR"},{"idsite":"2","name":"Docs","timezone":"UTC+5.5"}]`)
	s.OnJSON("SitesManager.getSitesIdWithAdminAccess", `[1,"3"]`)
	c := newClient(s, matomotest.Key)
	sites, err := c.Sites(context.Background())
	if err != nil || len(sites) != 2 || sites[1].ID != 2 || sites[0].Timezone != "Europe/Berlin" {
		t.Fatalf("Sites = %+v, %v", sites, err)
	}
	ids, err := c.AdminSiteIDs(context.Background())
	if err != nil || len(ids) != 2 || ids[1] != 3 {
		t.Fatalf("AdminSiteIDs = %v, %v", ids, err)
	}
}

func TestResponseTooLarge(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.OnJSON("VisitsSummary.get", `"`+strings.Repeat("x", matomo.MaxResponseBytes)+`"`)
	err := newClient(s, matomotest.Key).Call(context.Background(), "VisitsSummary.get", nil, nil)
	if !errors.Is(err, matomo.ErrResponseTooLarge) {
		t.Fatalf("want ErrResponseTooLarge, got %v", err)
	}
}

func TestMajorVersion(t *testing.T) {
	for v, want := range map[string]int{"5.14.2": 5, "6.1.0-alpha.20261104180410": 6, "": 0, "x": 0} {
		if got := matomo.MajorVersion(v); got != want {
			t.Errorf("MajorVersion(%q) = %d, want %d", v, got, want)
		}
	}
}
