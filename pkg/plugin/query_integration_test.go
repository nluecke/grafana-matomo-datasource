//go:build integration

package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"
)

// TestIntegrationQueries runs every query type against the configured instances and logs
// timings and result shapes (`make test-integration`). MATOMO_CLOUD_SITE selects the
// seeded Cloud site (default 1).
func TestIntegrationQueries(t *testing.T) {
	cloudSite := os.Getenv("MATOMO_CLOUD_SITE")
	if cloudSite == "" {
		cloudSite = "1"
	}
	targets := []struct{ name, url, token, site string }{
		{"local", os.Getenv("MATOMO_URL"), os.Getenv("MATOMO_VIEW_TOKEN"), "1"},
		{"matomo6", os.Getenv("MATOMO6_URL"), os.Getenv("MATOMO6_VIEW_TOKEN"), "1"},
		{"cloud", os.Getenv("MATOMO_CLOUD_URL"), os.Getenv("MATOMO_CLOUD_TOKEN"), cloudSite},
	}
	now := time.Now()
	last90 := backend.TimeRange{From: now.AddDate(0, 0, -89), To: now}
	last30 := backend.TimeRange{From: now.AddDate(0, 0, -29), To: now}
	queries := []struct {
		name      string
		queryType string
		model     string
		tr        backend.TimeRange
	}{
		{"summary range 30d", "summary", `{"module":"VisitsSummary","action":"get"}`, last30},
		{"evolution day 90d", "evolution", `{"module":"VisitsSummary","action":"get","metrics":["nb_visits","nb_uniq_visitors","bounce_rate"]}`, last90},
		{"evolution countries top 5", "evolution", `{"module":"UserCountry","action":"getCountry","metrics":["nb_visits"],"limit":5}`, last30},
		{"report pages flat 30d", "report", `{"module":"Actions","action":"getPageUrls","flat":true,"limit":10,"metrics":["nb_hits","nb_visits"]}`, last30},
		{"report goal 30d", "summary", `{"module":"Goals","action":"get","parameters":{"idGoal":1}}`, last30},
		{"report channels bounce 30d", "report", `{"module":"Referrers","action":"getReferrerType","metrics":["nb_visits","bounce_rate","avg_time_on_site"]}`, last30},
		{"live 30 min", "live", `{"lastMinutes":30}`, last30},
		{"visits 30d (20)", "visits", `{"limit":20}`, last30},
		{"visits 30d entry pages", "visits", `{"limit":20,"columns":["entryPageUrl","exitPageUrl"]}`, last30},
		{"annotations 90d", "annotations", `{"starredOnly":false}`, last90},
	}
	for _, tg := range targets {
		t.Run(tg.name, func(t *testing.T) {
			if tg.url == "" || tg.token == "" {
				t.Skip("not configured")
			}
			inst, err := NewDatasource(context.Background(), backend.DataSourceInstanceSettings{
				URL: tg.url, JSONData: []byte(`{}`),
				DecryptedSecureJSONData: map[string]string{"tokenAuth": tg.token},
			})
			if err != nil {
				t.Fatal(err)
			}
			ds := inst.(*Datasource)
			for _, q := range queries {
				model := strings.Replace(q.model, "{", fmt.Sprintf(`{"siteId":%q,`, tg.site), 1)
				req := &backend.QueryDataRequest{Queries: []backend.DataQuery{{
					RefID: "A", QueryType: q.queryType, JSON: json.RawMessage(model), TimeRange: q.tr,
					Interval: 24 * time.Hour, MaxDataPoints: 1000,
				}}}
				for _, pass := range []string{"cold", "cached"} {
					start := time.Now()
					res, err := ds.QueryData(context.Background(), req)
					if err != nil {
						t.Fatal(err)
					}
					r := res.Responses["A"]
					took := time.Since(start).Round(time.Millisecond)
					if r.Error != nil {
						t.Errorf("%s (%s): %v", q.name, pass, r.Error)
						continue
					}
					t.Logf("%-28s %-6s %6s  %s", q.name, pass, took, describeFrames(r.Frames))
				}
			}

			// One request with several queries and a segment: bundled into API.getBulkRequest.
			var bulk []backend.DataQuery
			for i, q := range queries[:4] {
				model := strings.Replace(q.model, "{", fmt.Sprintf(`{"siteId":%q,"segment":"deviceType==desktop",`, tg.site), 1)
				bulk = append(bulk, backend.DataQuery{RefID: string(rune('A' + i)), QueryType: q.queryType,
					JSON: json.RawMessage(model), TimeRange: q.tr, Interval: 24 * time.Hour, MaxDataPoints: 1000})
			}
			start := time.Now()
			res, err := ds.QueryData(context.Background(), &backend.QueryDataRequest{Queries: bulk})
			if err != nil {
				t.Fatal(err)
			}
			var parts []string
			for _, q := range bulk {
				r := res.Responses[q.RefID]
				if r.Error != nil {
					t.Errorf("bulk %s: %v", q.RefID, r.Error)
					continue
				}
				parts = append(parts, q.RefID+": "+describeFrames(r.Frames))
			}
			t.Logf("bulk, 4 queries, segment: %s  %s", time.Since(start).Round(time.Millisecond), strings.Join(parts, " | "))

			start = time.Now()
			status, body := callResource(t, ds, http.MethodGet, "reports", "reports?siteId="+tg.site)
			var reports []reportOption
			_ = json.Unmarshal(body, &reports)
			t.Logf("resource reports: HTTP %d, %d reports, %d bytes, %s", status, len(reports), len(body), time.Since(start).Round(time.Millisecond))
			status, body = callResource(t, ds, http.MethodGet, "segments", "segments?siteId="+tg.site)
			t.Logf("resource segments: HTTP %d, %d bytes", status, len(body))
			if status != http.StatusOK {
				t.Errorf("segments: %s", body)
			}
		})
	}
}

// TestIntegrationEvolutionSeriesCount: the number of series must not change the values
// (filter_limit applies to every period). The range lies in the seeded 90 days.
func TestIntegrationEvolutionSeriesCount(t *testing.T) {
	url, token := os.Getenv("MATOMO_URL"), os.Getenv("MATOMO_VIEW_TOKEN")
	if url == "" || token == "" {
		t.Skip("not configured")
	}
	inst, err := NewDatasource(context.Background(), backend.DataSourceInstanceSettings{
		URL: url, JSONData: []byte(`{}`), DecryptedSecureJSONData: map[string]string{"tokenAuth": token},
	})
	if err != nil {
		t.Fatal(err)
	}
	ds := inst.(*Datasource)
	to := time.Now()
	if v := os.Getenv("MATOMO_SEED_END"); v != "" { // seed older than today, YYYY-MM-DD
		if to, err = time.Parse("2006-01-02", v); err != nil {
			t.Fatal(err)
		}
	}
	query := func(limit int) data.Frames {
		res, err := ds.QueryData(context.Background(), &backend.QueryDataRequest{Queries: []backend.DataQuery{{
			RefID: "A", QueryType: "evolution", Interval: 24 * time.Hour, MaxDataPoints: 1000,
			JSON: json.RawMessage(fmt.Sprintf(`{"siteId":"1","module":"Actions","action":"getPageUrls",`+
				`"flat":true,"metrics":["nb_visits"],"limit":%d}`, limit)),
			TimeRange: backend.TimeRange{From: to.AddDate(0, 0, -59), To: to},
		}}})
		if err != nil {
			t.Fatal(err)
		}
		if err := res.Responses["A"].Error; err != nil {
			t.Fatal(err)
		}
		return res.Responses["A"].Frames
	}
	few, many := query(5), query(20)
	if len(few) != 5 || len(many) <= 5 {
		t.Skipf("%d and %d series: not enough pages in the last 60 days", len(few), len(many))
	}
	differ := 0
	for i, f := range few {
		a, b := f.Fields[1], many[i].Fields[1]
		if a.Labels["label"] != b.Labels["label"] {
			t.Errorf("series %d: %s with 5 series, %s with 20", i, a.Labels["label"], b.Labels["label"])
			continue
		}
		for j := range a.Len() {
			x, y := a.At(j).(*float64), b.At(j).(*float64)
			if (x == nil) != (y == nil) || (x != nil && *x != *y) {
				differ++
			}
		}
	}
	if differ > 0 {
		t.Errorf("%d values differ between 5 and 20 series", differ)
	}
}

func describeFrames(frames data.Frames) string {
	var parts []string
	for i, f := range frames {
		if i == 3 {
			parts = append(parts, fmt.Sprintf("… %d frames", len(frames)))
			break
		}
		var names []string
		for _, fld := range f.Fields {
			n := fld.Name
			if l := fld.Labels["label"]; l != "" {
				n += "{" + l + "}"
			}
			names = append(names, n)
		}
		s := fmt.Sprintf("%d rows [%s]", f.Rows(), strings.Join(names, ","))
		if f.Meta != nil {
			for _, n := range f.Meta.Notices {
				s += " notice: " + n.Text
			}
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, "; ")
}
