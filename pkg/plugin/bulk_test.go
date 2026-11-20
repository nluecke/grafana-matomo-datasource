package plugin

import (
	"strings"
	"testing"

	"github.com/nluecke/grafana-matomo-datasource/pkg/matomo"
	"github.com/nluecke/grafana-matomo-datasource/pkg/matomo/matomotest"
)

func bulkRequests(s *matomotest.Server) int {
	return countSingle(s, matomo.BulkMethod)
}

func countSingle(s *matomotest.Server, method string) int {
	n := 0
	for _, r := range s.Requests() {
		if r.Form.Get("method") == method {
			n++
		}
	}
	return n
}

var bulkQueries = []tq{
	{refID: "A", queryType: "summary", model: map[string]any{"siteId": "1"}, from: "2026-11-01T00:00:00Z", to: "2026-11-10T00:00:00Z"},
	{refID: "B", queryType: "report", model: map[string]any{"siteId": "1", "module": "UserCountry", "action": "getCountry"}, from: "2026-11-01T00:00:00Z", to: "2026-11-10T00:00:00Z"},
	{refID: "C", queryType: "live", model: map[string]any{"siteId": "1"}, from: "2026-11-20T00:00:00Z", to: "2026-11-20T10:00:00Z"},
	{refID: "D", queryType: "visits", model: map[string]any{"siteId": "1"}, from: "2026-11-20T00:00:00Z", to: "2026-11-20T10:00:00Z"},
}

func TestBulkBundlesTheCallsOfOneRequest(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.OnJSON("SitesManager.getSitesWithAtLeastViewAccess", querySitesJSON)
	s.OnJSON("VisitsSummary.get", `{"nb_visits":10}`)
	s.OnJSON("UserCountry.getCountry", `[{"label":"Germany","nb_visits":7}]`)
	s.OnJSON("Live.getCounters", `[{"visits":2,"actions":5,"visitors":2,"visitsConverted":0}]`)
	s.OnJSON("Live.getLastVisitsDetails", visitsJSON)
	ds := newQueryDS(t, s, `{"cacheTtlSeconds":300}`)

	res := runQueries(t, ds, bulkQueries...)
	for _, ref := range []string{"A", "B", "C", "D"} {
		if res[ref].Error != nil || len(res[ref].Frames) == 0 {
			t.Fatalf("%s: %v", ref, res[ref].Error)
		}
		if res[ref].Frames[0].RefID != ref {
			t.Errorf("%s: frame refId %q", ref, res[ref].Frames[0].RefID)
		}
	}
	if n := bulkRequests(s); n != 1 {
		t.Fatalf("bulk requests = %d, want 1", n)
	}
	if len(s.BulkItems()) != 3 {
		t.Errorf("bulk items = %d, want 3 (summary, report, live)", len(s.BulkItems()))
	}
	// The visit log is slow on large sites and stays a single call.
	if countSingle(s, "Live.getLastVisitsDetails") != 1 {
		t.Error("visits must not be bundled")
	}
	for _, m := range []string{"VisitsSummary.get", "UserCountry.getCountry", "Live.getCounters"} {
		if countSingle(s, m) != 0 {
			t.Errorf("%s sent as a single call", m)
		}
	}

	// Second run: everything cached, no requests at all.
	before := len(s.Requests())
	res = runQueries(t, ds, bulkQueries...)
	if res["B"].Error != nil {
		t.Fatal(res["B"].Error)
	}
	if got := len(s.Requests()) - before; got != 0 {
		t.Errorf("requests on second run = %d, want 0", got)
	}
}

func TestBulkItemErrorOnlyFailsItsQuery(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.OnJSON("SitesManager.getSitesWithAtLeastViewAccess", querySitesJSON)
	s.OnJSON("VisitsSummary.get", `{"result":"error","message":"The segment condition 'foo' is not valid."}`)
	s.OnJSON("UserCountry.getCountry", `[{"label":"Germany","nb_visits":7}]`)
	ds := newQueryDS(t, s, `{"cacheTtlSeconds":300}`)

	res := runQueries(t, ds, bulkQueries[0], bulkQueries[1])
	if res["A"].Error == nil || res["A"].Error.Error() != "Matomo: The segment condition 'foo' is not valid." {
		t.Errorf("A: %v", res["A"].Error)
	}
	if res["B"].Error != nil || res["B"].Frames[0].Rows() != 1 {
		t.Errorf("B: %v", res["B"].Error)
	}
	// The error is not cached: the next run asks again.
	runQueries(t, ds, bulkQueries[0], bulkQueries[1])
	if n := countCalls(s, "VisitsSummary.get"); n != 2 {
		t.Errorf("VisitsSummary.get calls = %d, want 2", n)
	}
	if n := countCalls(s, "UserCountry.getCountry"); n != 1 {
		t.Errorf("UserCountry.getCountry calls = %d, want 1 (cached)", n)
	}
}

func TestBulkFailureFallsBackToSingleCalls(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.OnJSON("SitesManager.getSitesWithAtLeastViewAccess", querySitesJSON)
	s.On(matomo.BulkMethod, matomotest.Response{Status: 500, Body: `{"result":"error","message":"Internal error"}`})
	s.OnJSON("VisitsSummary.get", `{"nb_visits":10}`)
	s.OnJSON("UserCountry.getCountry", `[{"label":"Germany","nb_visits":7}]`)
	ds := newQueryDS(t, s, `{}`)

	res := runQueries(t, ds, bulkQueries[0], bulkQueries[1])
	if res["A"].Error != nil || res["B"].Error != nil {
		t.Fatalf("A: %v, B: %v", res["A"].Error, res["B"].Error)
	}
	if countSingle(s, "VisitsSummary.get") != 1 || countSingle(s, "UserCountry.getCountry") != 1 {
		t.Error("want single calls after the failed bulk request")
	}
}

func TestBulkSendsIdenticalCallsOnce(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.OnJSON("SitesManager.getSitesWithAtLeastViewAccess", querySitesJSON)
	s.OnJSON("VisitsSummary.get", `{"nb_visits":10,"bounce_rate":0.5}`)
	s.OnJSON("Live.getCounters", `[{"visits":2}]`)
	ds := newQueryDS(t, s, `{}`)

	a := bulkQueries[0]
	b := a
	b.refID = "B"
	b.model = map[string]any{"siteId": "1", "metrics": []string{"bounce_rate"}}
	res := runQueries(t, ds, a, b, bulkQueries[2])
	if res["A"].Error != nil || res["B"].Error != nil {
		t.Fatal(res["A"].Error, res["B"].Error)
	}
	if n := len(s.BulkItems()); n != 2 {
		t.Errorf("bulk items = %d, want 2", n)
	}
	if got := len(res["B"].Frames[0].Fields); got != 1 || !strings.Contains(res["B"].Frames[0].Fields[0].Name, "bounce_rate") {
		t.Errorf("B fields = %v", res["B"].Frames[0].Fields)
	}
}
