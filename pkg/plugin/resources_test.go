package plugin

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/nluecke/grafana-matomo-datasource/pkg/matomo/matomotest"
)

func callResource(t *testing.T, ds *Datasource, method, path, rawURL string) (int, []byte) {
	t.Helper()
	var got *backend.CallResourceResponse
	err := ds.CallResource(context.Background(), &backend.CallResourceRequest{Method: method, Path: path, URL: rawURL},
		backend.CallResourceResponseSenderFunc(func(r *backend.CallResourceResponse) error { got = r; return nil }))
	if err != nil {
		t.Fatal(err)
	}
	return got.Status, got.Body
}

const reportMetadataJSON = `[
 {"category":"Visitors","subcategory":"Overview","name":"Visits Summary","module":"VisitsSummary","action":"get",
  "metrics":{"nb_visits":"Visits","nb_uniq_visitors":"Unique visitors"},
  "processedMetrics":{"bounce_rate":"Bounce Rate","nb_visits":"Visits"},
  "metricTypes":{"nb_visits":"number","bounce_rate":"percent"},
  "metricsDocumentation":{"nb_visits":"If a visitor comes to your website for the first time …"},
  "uniqueId":"VisitsSummary_get"},
 {"category":"Goals","name":"Goal Checkout","module":"Goals","action":"get","parameters":{"idGoal":1},
  "metrics":{"nb_conversions":"Conversions"},"uniqueId":"Goals_get_idGoal--1"},
 {"category":"Broken","name":"Bad","module":"Evil;","action":"get","metrics":{}}
]`

func TestResourceReports(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.OnJSON("SitesManager.getSitesWithAtLeastViewAccess", querySitesJSON)
	s.OnJSON("API.getReportMetadata", reportMetadataJSON)
	ds := newQueryDS(t, s, `{}`)

	status, body := callResource(t, ds, http.MethodGet, "reports", "reports?siteId=1")
	if status != http.StatusOK {
		t.Fatalf("status %d: %s", status, body)
	}
	var reports []reportOption
	if err := json.Unmarshal(body, &reports); err != nil {
		t.Fatal(err)
	}
	if len(reports) != 2 {
		t.Fatalf("reports = %d, want 2 (invalid module dropped)", len(reports))
	}
	vs := reports[0]
	ids := []string{}
	for _, m := range vs.Metrics {
		ids = append(ids, m.ID)
	}
	if strings.Join(ids, ",") != "nb_visits,nb_uniq_visitors,bounce_rate" {
		t.Errorf("metric order/dedup: %v", ids)
	}
	if vs.Metrics[2].Type != "percent" || !strings.HasPrefix(vs.Metrics[0].Description, "If a visitor") {
		t.Errorf("metric details: %+v", vs.Metrics)
	}
	if reports[1].Parameters["idGoal"] != float64(1) {
		t.Errorf("parameters: %v", reports[1].Parameters)
	}
	call := lastCall(t, s, "API.getReportMetadata")
	if call["idSite"] != "1" || call["period"] != "day" {
		t.Errorf("params %v", call)
	}
}

func TestResourceSitesAndSegments(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.OnJSON("SitesManager.getSitesWithAtLeastViewAccess", querySitesJSON)
	s.OnJSON("SegmentEditor.getAll", `[{"definition":"deviceType==smartphone","name":"Mobile"}]`)
	s.OnJSON("API.getSegmentsMetadata", `[{"segment":"countryCode","name":"Country","category":"Visit location","type":"dimension"}]`)
	s.OnJSON("API.getSuggestedValuesForSegment", `["de","us",42]`)
	ds := newQueryDS(t, s, `{"defaultSiteId":1}`)

	status, body := callResource(t, ds, http.MethodGet, "sites", "sites")
	if status != http.StatusOK || !strings.Contains(string(body), `{"id":3,"name":"Status Page","timezone":"Asia/Kolkata","currency":"INR"}`) {
		t.Errorf("sites %d %s", status, body)
	}
	status, body = callResource(t, ds, http.MethodGet, "segments", "segments")
	if status != http.StatusOK || !strings.Contains(string(body), `"saved":[{"segment":"deviceType==smartphone","name":"Mobile"}]`) ||
		!strings.Contains(string(body), `"segment":"countryCode"`) {
		t.Errorf("segments %d %s", status, body)
	}
	if lastCall(t, s, "API.getSegmentsMetadata")["idSites"] != "1" {
		t.Error("idSites not set from default site")
	}
	status, body = callResource(t, ds, http.MethodGet, "segment-values", "segment-values?siteId=3&segment=countryCode")
	if status != http.StatusOK || string(body) != `["de","us","42"]` {
		t.Errorf("segment-values %d %s", status, body)
	}
	if c := lastCall(t, s, "API.getSuggestedValuesForSegment"); c["segmentName"] != "countryCode" || c["idSite"] != "3" {
		t.Errorf("params %v", c)
	}
}

func TestResourceErrors(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.OnJSON("SitesManager.getSitesWithAtLeastViewAccess", querySitesJSON)
	ds := newQueryDS(t, s, `{}`)
	cases := []struct {
		method, path, url string
		status            int
		want              string
	}{
		{http.MethodPost, "sites", "sites", http.StatusMethodNotAllowed, "Method not allowed."},
		{http.MethodGet, "nope", "nope", http.StatusNotFound, "Not found."},
		{http.MethodGet, "reports", "reports", http.StatusBadRequest, "Select a site."},
		{http.MethodGet, "reports", "reports?siteId=2", http.StatusBadRequest, "Site 2 does not exist or the token has no view access to it."},
		{http.MethodGet, "segment-values", "segment-values?siteId=1&segment=a%26b", http.StatusBadRequest, "Select a segment dimension."},
	}
	for _, c := range cases {
		status, body := callResource(t, ds, c.method, c.path, c.url)
		var e map[string]string
		_ = json.Unmarshal(body, &e)
		if status != c.status || e["error"] != c.want {
			t.Errorf("%s %s: %d %s", c.method, c.url, status, body)
		}
	}
}

func TestResourceMatomoURL(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	ds := newDS(t, s.URL+"/analytics/index.php", `{}`, matomotest.Key)

	status, body := callResource(t, ds, http.MethodGet, "matomo-url", "matomo-url")
	if status != http.StatusOK {
		t.Fatalf("status %d: %s", status, body)
	}
	var got struct{ URL string }
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatal(err)
	}
	if want := s.URL + "/analytics/"; got.URL != want {
		t.Errorf("url = %q, want %q", got.URL, want)
	}
	if n := len(s.Requests()); n != 0 {
		t.Errorf("matomo-url must not call Matomo, got %d requests", n)
	}
}
