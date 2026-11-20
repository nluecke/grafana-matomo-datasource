package matomo_test

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/nluecke/grafana-matomo-datasource/pkg/matomo"
	"github.com/nluecke/grafana-matomo-datasource/pkg/matomo/matomotest"
)

func TestBulkReturnsResultsInOrderWithItemErrors(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.OnJSON("VisitsSummary.get", `{"nb_visits":3}`)
	s.OnJSON("Live.getCounters", `[{"visits":1}]`)

	segment := "pageUrl=@%2Fproducts;deviceType==smartphone"
	bodies, errs, err := newClient(s, matomotest.Key).Bulk(context.Background(), []matomo.BulkCall{
		{Method: "VisitsSummary.get", Params: matomo.Params("idSite", "1", "period", "day", "date", "today", "segment", segment)},
		{Method: "Goals.getUnknown", Params: matomo.Params("idSite", "1")},
		{Method: "Live.getCounters", Params: matomo.Params("idSite", "1", "lastMinutes", "30")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if string(bodies[0]) != `{"nb_visits":3}` || string(bodies[2]) != `[{"visits":1}]` || bodies[1] != nil {
		t.Errorf("bodies = %q", bodies)
	}
	var apiErr *matomo.APIError
	if errs[0] != nil || errs[2] != nil || !errors.As(errs[1], &apiErr) || !strings.Contains(apiErr.Message, "does not exist") {
		t.Errorf("errs = %v", errs)
	}

	reqs := s.Requests()
	if len(reqs) != 1 || reqs[0].Form.Get("method") != matomo.BulkMethod || reqs[0].Form.Get("token_auth") != matomotest.Key {
		t.Fatalf("want one bulk request with the token in the body, got %+v", reqs)
	}
	items := s.BulkItems()
	if len(items) != 3 {
		t.Fatalf("want 3 inner calls, got %d", len(items))
	}
	for _, in := range items {
		if in.Get("format_metrics") != "0" || in.Get("language") != "en" || in.Has("token_auth") || in.Has("module") {
			t.Errorf("inner call %v", in)
		}
	}
	if got := items[0].Get("segment"); got != segment {
		t.Errorf("segment = %q, want %q (encoded exactly once per level)", got, segment)
	}
}

func TestBulkRejectsWriteMethodsBeforeSending(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	_, _, err := newClient(s, matomotest.Key).Bulk(context.Background(), []matomo.BulkCall{
		{Method: "VisitsSummary.get", Params: url.Values{}},
		{Method: "Annotations.add", Params: matomo.Params("idSite", "1", "note", "x")},
	})
	if !errors.Is(err, matomo.ErrNotAllowed) {
		t.Fatalf("want ErrNotAllowed, got %v", err)
	}
	if len(s.Requests()) != 0 {
		t.Error("nothing may be sent")
	}
}

func TestBulkRejectsInnerTokenAndSize(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	c := newClient(s, matomotest.Key)
	if _, _, err := c.Bulk(context.Background(), []matomo.BulkCall{
		{Method: "VisitsSummary.get", Params: matomo.Params("token_auth", "other")},
	}); !errors.Is(err, matomo.ErrNotAllowed) {
		t.Errorf("inner token_auth: want ErrNotAllowed, got %v", err)
	}
	calls := make([]matomo.BulkCall, matomo.MaxBulkCalls+1)
	for i := range calls {
		calls[i] = matomo.BulkCall{Method: "VisitsSummary.get"}
	}
	if _, _, err := c.Bulk(context.Background(), calls); err == nil {
		t.Error("too many calls must be rejected")
	}
	if len(s.Requests()) != 0 {
		t.Error("nothing may be sent")
	}
}

func TestBulkResultCountMismatchIsAnError(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.OnJSON(matomo.BulkMethod, `[{"nb_visits":1}]`)
	_, _, err := newClient(s, matomotest.Key).Bulk(context.Background(), []matomo.BulkCall{
		{Method: "VisitsSummary.get"}, {Method: "Live.getCounters"},
	})
	if err == nil || !strings.Contains(err.Error(), "1 results for 2 calls") {
		t.Fatalf("got %v", err)
	}
}
