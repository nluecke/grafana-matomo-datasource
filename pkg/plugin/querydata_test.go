package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"
	"github.com/nluecke/grafana-matomo-datasource/pkg/matomo/matomotest"
)

const querySitesJSON = `[{"idsite":1,"name":"Demo Shop","timezone":"Europe/Berlin","currency":"EUR"},` +
	`{"idsite":3,"name":"Status Page","timezone":"Asia/Kolkata","currency":"INR"}]`

// fixedNow is "today" for all query tests: 2026-11-20 11:00 Berlin.
var fixedNow = time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)

func newQueryDS(t *testing.T, s *matomotest.Server, jsonData string) *Datasource {
	t.Helper()
	ds := newDS(t, s.URL+"/", jsonData, matomotest.Key)
	ds.now = func() time.Time { return fixedNow }
	return ds
}

type tq struct {
	refID     string
	queryType string
	model     map[string]any
	from, to  string
	interval  time.Duration
	maxPoints int64
}

func runQueries(t *testing.T, ds *Datasource, qs ...tq) map[string]backend.DataResponse {
	t.Helper()
	req := &backend.QueryDataRequest{}
	for _, q := range qs {
		b, _ := json.Marshal(q.model)
		if q.refID == "" {
			q.refID = "A"
		}
		if q.interval == 0 {
			q.interval = 24 * time.Hour
		}
		req.Queries = append(req.Queries, backend.DataQuery{
			RefID: q.refID, QueryType: q.queryType, JSON: b, Interval: q.interval, MaxDataPoints: q.maxPoints,
			TimeRange: backend.TimeRange{From: utc(q.from), To: utc(q.to)},
		})
	}
	res, err := ds.QueryData(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return res.Responses
}

func lastCall(t *testing.T, s *matomotest.Server, method string) map[string]string {
	t.Helper()
	var found map[string]string
	for _, r := range s.Requests() {
		if r.RawQuery != "" {
			t.Errorf("request has a query string: %s", r.RawQuery)
		}
		if r.Form.Get("method") == method {
			found = flatten(r.Form)
		}
	}
	for _, in := range s.BulkItems() {
		if in.Get("method") == method {
			found = flatten(in)
		}
	}
	if found == nil {
		t.Fatalf("no request for %s", method)
	}
	return found
}

func flatten(v url.Values) map[string]string {
	m := map[string]string{}
	for k := range v {
		m[k] = v.Get(k)
	}
	return m
}

// countCalls counts single and bulk calls of a method.
func countCalls(s *matomotest.Server, method string) int {
	n := 0
	for _, r := range s.Requests() {
		if r.Form.Get("method") == method {
			n++
		}
	}
	for _, in := range s.BulkItems() {
		if in.Get("method") == method {
			n++
		}
	}
	return n
}

func floatAt(t *testing.T, f *data.Field, i int) *float64 {
	t.Helper()
	v, ok := f.At(i).(*float64)
	if !ok {
		t.Fatalf("field %s is %T", f.Name, f.At(i))
	}
	return v
}

func fieldByName(t *testing.T, fr *data.Frame, name string) *data.Field {
	t.Helper()
	f, _ := fr.FieldByName(name)
	if f == nil {
		t.Fatalf("no field %s in %v", name, fr.Fields)
	}
	return f
}

func noticeTexts(fr *data.Frame) string {
	if fr.Meta == nil {
		return ""
	}
	var s []string
	for _, n := range fr.Meta.Notices {
		s = append(s, n.Text)
	}
	return strings.Join(s, " | ")
}

func TestSummaryRangeDropsUniques(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.OnJSON("SitesManager.getSitesWithAtLeastViewAccess", querySitesJSON)
	s.OnJSON("VisitsSummary.get", `{"nb_visits":3047,"nb_actions":9012,"bounce_rate":0.42,"avg_time_on_site":243}`)
	ds := newQueryDS(t, s, `{}`)

	res := runQueries(t, ds, tq{queryType: "summary", model: map[string]any{
		"siteId": "1", "module": "VisitsSummary", "action": "get",
		"metrics": []string{"nb_visits", "nb_uniq_visitors", "bounce_rate", "avg_time_on_site"},
	}, from: "2026-11-13T10:00:00Z", to: "2026-11-20T10:00:00Z"})["A"]
	if res.Error != nil {
		t.Fatal(res.Error)
	}
	call := lastCall(t, s, "VisitsSummary.get")
	if call["period"] != "range" || call["date"] != "2026-11-13,2026-11-20" || call["idSite"] != "1" ||
		call["format_metrics"] != "0" || call["token_auth"] != matomotest.Key {
		t.Errorf("unexpected params %v", call)
	}
	fr := res.Frames[0]
	if _, idx := fr.FieldByName("nb_uniq_visitors"); idx != -1 {
		t.Error("nb_uniq_visitors must be omitted for a range")
	}
	if !strings.Contains(noticeTexts(fr), "nb_uniq_visitors omitted") {
		t.Errorf("notices: %s", noticeTexts(fr))
	}
	if v := floatAt(t, fieldByName(t, fr, "bounce_rate"), 0); *v != 0.42 {
		t.Errorf("bounce_rate = %v", *v)
	}
	if u := fieldByName(t, fr, "bounce_rate").Config.Unit; u != "percentunit" {
		t.Errorf("unit = %q", u)
	}
	if u := fieldByName(t, fr, "avg_time_on_site").Config.Unit; u != "s" {
		t.Errorf("unit = %q", u)
	}
}

func TestSummaryCalendarWeekKeepsUniques(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.OnJSON("SitesManager.getSitesWithAtLeastViewAccess", querySitesJSON)
	s.OnJSON("VisitsSummary.get", `{"nb_visits":3047,"nb_uniq_visitors":1854}`)
	ds := newQueryDS(t, s, `{"defaultSiteId":1}`)

	// Grafana "Previous week" in Berlin: Mon 2026-11-09 00:00 to Sun 2026-11-15 23:59:59.999.
	res := runQueries(t, ds, tq{queryType: "summary", model: map[string]any{},
		from: "2026-11-08T23:00:00Z", to: "2026-11-15T22:59:59.999Z"})["A"]
	if res.Error != nil {
		t.Fatal(res.Error)
	}
	call := lastCall(t, s, "VisitsSummary.get")
	if call["period"] != "week" || call["date"] != "2026-11-09" || call["idSite"] != "1" {
		t.Errorf("unexpected params %v", call)
	}
	if v := floatAt(t, fieldByName(t, res.Frames[0], "nb_uniq_visitors"), 0); *v != 1854 {
		t.Errorf("uniques = %v", *v)
	}
}

func TestEvolutionEmptyDaysAndDST(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.OnJSON("SitesManager.getSitesWithAtLeastViewAccess", querySitesJSON)
	s.OnJSON("VisitsSummary.get", `{"2026-10-24":{"nb_visits":400,"bounce_rate":0.4},`+
		`"2026-10-25":[],"2026-10-26":{"nb_visits":"420","bounce_rate":0.5}}`)
	ds := newQueryDS(t, s, `{}`)

	res := runQueries(t, ds, tq{queryType: "evolution", model: map[string]any{
		"siteId": "1", "module": "VisitsSummary", "action": "get", "metrics": []string{"nb_visits", "bounce_rate"},
	}, from: "2026-10-23T22:00:00Z", to: "2026-10-26T22:59:59.999Z", interval: time.Hour, maxPoints: 1000})["A"]
	if res.Error != nil {
		t.Fatal(res.Error)
	}
	call := lastCall(t, s, "VisitsSummary.get")
	if call["period"] != "day" || call["date"] != "2026-10-24,2026-10-26" {
		t.Errorf("unexpected params %v", call)
	}
	fr := res.Frames[0]
	times := fieldByName(t, fr, "time")
	want := []string{"2026-10-23T22:00:00Z", "2026-10-24T22:00:00Z", "2026-10-25T23:00:00Z"}
	for i, w := range want {
		if got := times.At(i).(time.Time).Format(time.RFC3339); got != w {
			t.Errorf("time[%d] = %s, want %s", i, got, w)
		}
	}
	visits := fieldByName(t, fr, "nb_visits")
	if v := floatAt(t, visits, 1); v == nil || *v != 0 {
		t.Errorf("empty day visits = %v, want 0", v)
	}
	if v := floatAt(t, visits, 2); v == nil || *v != 420 {
		t.Errorf("string number not parsed: %v", v)
	}
	if v := floatAt(t, fieldByName(t, fr, "bounce_rate"), 1); v != nil {
		t.Errorf("empty day bounce rate = %v, want null", *v)
	}
	if !strings.Contains(noticeTexts(fr), "by day at the finest") {
		t.Errorf("missing interval notice: %s", noticeTexts(fr))
	}

	// 30 days at an hourly interval: daily points are plenty, no notice.
	res = runQueries(t, ds, tq{queryType: "evolution", model: map[string]any{"siteId": "1"},
		from: "2026-10-01T00:00:00Z", to: "2026-10-31T00:00:00Z", interval: time.Hour, maxPoints: 1000})["A"]
	if res.Error != nil || strings.Contains(noticeTexts(res.Frames[0]), "finest") {
		t.Errorf("notice for 30 days: %v %s", res.Error, noticeTexts(res.Frames[0]))
	}
}

func TestEvolutionRowsTopN(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.OnJSON("SitesManager.getSitesWithAtLeastViewAccess", querySitesJSON)
	s.OnJSON("UserCountry.getCountry", `{`+
		`"2026-11-18":[{"label":"Germany","nb_visits":120},{"label":"France","nb_visits":40},{"label":"Japan","nb_visits":5}],`+
		`"2026-11-19":[],`+
		`"2026-11-20":[{"label":"France","nb_visits":50},{"label":"Germany","nb_visits":100}]}`)
	ds := newQueryDS(t, s, `{}`)

	res := runQueries(t, ds, tq{queryType: "evolution", model: map[string]any{
		"siteId": "1", "module": "UserCountry", "action": "getCountry", "metrics": []string{"nb_visits"}, "limit": 2,
	}, from: "2026-11-17T23:00:00Z", to: "2026-11-20T10:00:00Z"})["A"]
	if res.Error != nil {
		t.Fatal(res.Error)
	}
	call := lastCall(t, s, "UserCountry.getCountry")
	if call["filter_limit"] != "100" || call["filter_sort_column"] != "nb_visits" ||
		call["filter_sort_order"] != "desc" || call["hideColumns"] != "goals" {
		t.Errorf("unexpected params %v", call)
	}
	if len(res.Frames) != 2 {
		t.Fatalf("frames = %d, want 2 (top 2)", len(res.Frames))
	}
	f0 := fieldByName(t, res.Frames[0], "nb_visits")
	if f0.Labels["label"] != "Germany" || *floatAt(t, f0, 1) != 0 || *floatAt(t, f0, 2) != 100 {
		t.Errorf("first series %v", f0.Labels)
	}
	if res.Frames[1].Fields[1].Labels["label"] != "France" {
		t.Errorf("second series %v", res.Frames[1].Fields[1].Labels)
	}
	if f0.Config == nil || f0.Config.DisplayNameFromDS != "Germany" {
		t.Errorf("display name %+v, want Germany for a single metric", f0.Config)
	}
}

// filter_limit applies to every period: a label missing in a period with as many rows as
// requested may have been cut off and must not become 0.
func TestEvolutionRowsCutOff(t *testing.T) {
	rows := func(n int, extra string) string {
		var b strings.Builder
		b.WriteString("[" + extra)
		for i := range n {
			if i > 0 || extra != "" {
				b.WriteString(",")
			}
			fmt.Fprintf(&b, `{"label":"/p%d","nb_visits":%d}`, i, 500-i)
		}
		return b.String() + "]"
	}
	s := matomotest.New()
	defer s.Close()
	s.OnJSON("SitesManager.getSitesWithAtLeastViewAccess", querySitesJSON)
	s.OnJSON("Actions.getPageUrls", `{"2026-11-18":`+rows(99, `{"label":"/sale","nb_visits":9000}`)+
		`,"2026-11-19":`+rows(100, "")+`,"2026-11-20":`+rows(99, "")+`}`)
	ds := newQueryDS(t, s, `{}`)

	query := func(limit int) data.Frames {
		res := runQueries(t, ds, tq{queryType: "evolution", model: map[string]any{
			"siteId": "1", "module": "Actions", "action": "getPageUrls", "metrics": []string{"nb_visits"}, "limit": limit,
		}, from: "2026-11-17T23:00:00Z", to: "2026-11-20T10:00:00Z"})["A"]
		if res.Error != nil {
			t.Fatal(res.Error)
		}
		return res.Frames
	}

	few, many := query(5), query(20)
	if len(few) != 5 || len(many) != 20 {
		t.Fatalf("frames = %d and %d, want 5 and 20", len(few), len(many))
	}
	for i := range few {
		a, b := fieldByName(t, few[i], "nb_visits"), fieldByName(t, many[i], "nb_visits")
		if a.Labels["label"] != b.Labels["label"] {
			t.Errorf("series %d: %s with 5 series, %s with 20", i, a.Labels["label"], b.Labels["label"])
		}
	}
	sale := fieldByName(t, few[0], "nb_visits")
	if sale.Labels["label"] != "/sale" {
		t.Fatalf("first series %v", sale.Labels)
	}
	if v := floatAt(t, sale, 1); v != nil {
		t.Errorf("possibly cut off = %v, want null", *v)
	}
	if v := floatAt(t, sale, 2); v == nil || *v != 0 {
		t.Errorf("complete period = %v, want 0", v)
	}
	if !strings.Contains(noticeTexts(few[0]), "not among the top 100 rows") {
		t.Errorf("missing gap notice: %s", noticeTexts(few[0]))
	}
}

func TestEvolutionRowLimit(t *testing.T) {
	r := func(days int) DateRange {
		start := Date{2020, time.January, 1}
		return DateRange{Start: start, End: start.AddDays(days - 1)}
	}
	for _, c := range []struct {
		days   int
		period Period
		series int
		want   int
	}{
		{1, PeriodDay, 5, 100},
		{90, PeriodDay, 20, 100},
		{400, PeriodDay, 5, 50},
		{2000, PeriodDay, 5, 10},
		{2000, PeriodDay, 20, 40},
		{2000, PeriodMonth, 20, 100},
	} {
		if got := evolutionRowLimit(r(c.days), c.period, c.series); got != c.want {
			t.Errorf("%d days by %s, %d series: %d rows, want %d", c.days, c.period, c.series, got, c.want)
		}
	}
}

func TestReportTable(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.OnJSON("SitesManager.getSitesWithAtLeastViewAccess", querySitesJSON)
	s.OnJSON("Actions.getPageUrls", `[{"label":"/products","nb_hits":"812","nb_visits":700,"bounce_rate":0.31,"idsubdatatable":4,"segment":"pageUrl==x"},`+
		`{"label":"/cart","nb_hits":300,"nb_visits":280,"bounce_rate":0.1}]`)
	ds := newQueryDS(t, s, `{}`)

	res := runQueries(t, ds, tq{queryType: "report", model: map[string]any{
		"siteId": "1", "module": "Actions", "action": "getPageUrls", "flat": true, "limit": 25,
		"parameters": map[string]any{"idGoal": 1},
	}, from: "2026-10-31T23:00:00Z", to: "2026-11-30T22:59:59.999Z"})["A"]
	if res.Error != nil {
		t.Fatal(res.Error)
	}
	call := lastCall(t, s, "Actions.getPageUrls")
	// The whole of November, clamped to today: Matomo's month period up to today.
	if call["period"] != "month" || call["date"] != "2026-11-01" || call["flat"] != "1" ||
		call["filter_limit"] != "25" || call["idGoal"] != "1" {
		t.Errorf("unexpected params %v", call)
	}
	fr := res.Frames[0]
	if fr.Rows() != 2 || fr.Fields[0].Name != "label" || fr.Fields[0].At(0) != "/products" {
		t.Fatalf("frame %v", fr.Fields)
	}
	if _, idx := fr.FieldByName("idsubdatatable"); idx != -1 {
		t.Error("idsubdatatable is not a metric")
	}
	if v := floatAt(t, fieldByName(t, fr, "nb_hits"), 0); *v != 812 {
		t.Errorf("nb_hits = %v", *v)
	}
}

func TestLiveCounters(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.OnJSON("SitesManager.getSitesWithAtLeastViewAccess", querySitesJSON)
	s.OnJSON("Live.getCounters", `[{"visits":478,"actions":1419,"visitors":473,"visitsConverted":25}]`)
	ds := newQueryDS(t, s, `{}`)

	res := runQueries(t, ds, tq{queryType: "live", model: map[string]any{"siteId": "3"},
		from: "2026-11-20T09:00:00Z", to: "2026-11-20T10:00:00Z"})["A"]
	if res.Error != nil {
		t.Fatal(res.Error)
	}
	if lastCall(t, s, "Live.getCounters")["lastMinutes"] != "30" {
		t.Error("default lastMinutes")
	}
	if v := floatAt(t, fieldByName(t, res.Frames[0], "visits"), 0); *v != 478 {
		t.Errorf("visits = %v", *v)
	}
}

func TestSiteTimeZoneUsed(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.OnJSON("SitesManager.getSitesWithAtLeastViewAccess", querySitesJSON)
	s.OnJSON("VisitsSummary.get", `{"nb_visits":1,"nb_actions":2}`)
	ds := newQueryDS(t, s, `{}`)
	// 21:40 UTC is already the next day in Kolkata.
	runQueries(t, ds, tq{queryType: "summary", model: map[string]any{"siteId": "3"},
		from: "2026-11-05T21:40:00Z", to: "2026-11-05T21:45:00Z"})
	if d := lastCall(t, s, "VisitsSummary.get")["date"]; d != "2026-11-06" {
		t.Errorf("date = %s, want site-local 2026-11-06", d)
	}
}

func TestQueryCache(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.OnJSON("SitesManager.getSitesWithAtLeastViewAccess", querySitesJSON)
	s.OnJSON("VisitsSummary.get", `{"nb_visits":1,"nb_actions":2}`)
	ds := newQueryDS(t, s, `{"cacheTtlSeconds":60}`)
	q := tq{queryType: "summary", model: map[string]any{"siteId": "1"},
		from: "2026-11-01T00:00:00Z", to: "2026-11-05T00:00:00Z"}
	runQueries(t, ds, q)
	runQueries(t, ds, q)
	if n := countCalls(s, "VisitsSummary.get"); n != 1 {
		t.Errorf("calls = %d, want 1 (cached)", n)
	}
	if n := countCalls(s, "SitesManager.getSitesWithAtLeastViewAccess"); n != 1 {
		t.Errorf("site list calls = %d, want 1", n)
	}
	// Closed period: long TTL; range with today: configured TTL.
	berlin := mustLoc(t, "Europe/Berlin")
	if got := ds.ttl(DateRange{Date{2026, 11, 1}, Date{2026, 11, 5}}, berlin); got != closedPeriodTTL {
		t.Errorf("closed ttl = %s", got)
	}
	if got := ds.ttl(DateRange{Date{2026, 11, 1}, Date{2026, 11, 20}}, berlin); got != time.Minute {
		t.Errorf("today ttl = %s", got)
	}

	off := newQueryDS(t, s, `{"cacheTtlSeconds":0}`)
	runQueries(t, off, q)
	runQueries(t, off, q)
	if n := countCalls(s, "VisitsSummary.get"); n != 3 {
		t.Errorf("calls = %d, want 3 (cache off)", n)
	}
}

func TestQueryErrors(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.OnJSON("SitesManager.getSitesWithAtLeastViewAccess", querySitesJSON)
	s.On("VisitsSummary.get",
		matomotest.Response{Body: `{"result":"error","message":"The segment condition 'foo' is not valid."}`},
		matomotest.Response{Body: `{"result":"error","message":"SQLSTATE[42S22]: Column not found in /var/www/html/core/Db.php"}`},
		matomotest.Response{Status: 401, Body: `{"result":"error","message":"You can't access this resource as it requires 'view' access for the website id = 1."}`},
	)
	ds := newQueryDS(t, s, `{"cacheTtlSeconds":0}`)
	q := tq{queryType: "summary", model: map[string]any{"siteId": "1", "segment": "foo"},
		from: "2026-11-01T00:00:00Z", to: "2026-11-05T00:00:00Z"}

	wants := []string{
		"Matomo: The segment condition 'foo' is not valid.",
		"Matomo rejected the query. See the Grafana server log for details.",
		"Matomo denied access (401): the token is invalid or has no view access to this site.",
	}
	for _, want := range wants {
		res := runQueries(t, ds, q)["A"]
		if res.Error == nil || res.Error.Error() != want {
			t.Errorf("error = %v, want %q", res.Error, want)
		}
		if res.Error != nil {
			assertClean(t, res.Error.Error(), s.URL)
		}
	}

	cases := []struct {
		model map[string]any
		qt    string
		want  string
	}{
		{map[string]any{"siteId": "2"}, "summary", "Site 2 does not exist or the token has no view access to it."},
		{map[string]any{}, "summary", "Select a site."},
		{map[string]any{"siteId": "$site"}, "summary", "The site variable $site has no value."},
		{map[string]any{"siteId": "1", "module": "UsersManager;", "action": "get"}, "report", "Select a report."},
		{map[string]any{"siteId": "1", "parameters": map[string]any{"token_auth": "x"}}, "summary", `Report parameter "token_auth" is not supported.`},
		{map[string]any{"siteId": "1", "parameters": map[string]any{"idGoal": "1&method=x"}}, "summary", `Report parameter "idGoal": invalid value.`},
		{map[string]any{"siteId": "1", "metrics": []string{"a b"}}, "summary", `Invalid metric name "a b".`},
		{map[string]any{"siteId": "1", "columns": []string{"visitIp", "password"}}, "visits", `Unknown visit column "password".`},
		{map[string]any{"siteId": "1", "limit": 101}, "visits", "At most 100 visits can be shown."},
		{map[string]any{"siteId": "1"}, "nope", `Unknown query type "nope".`},
		{map[string]any{"siteId": "1", "period": "hour"}, "evolution", "Period must be auto, day, week or month."},
	}
	for _, c := range cases {
		res := runQueries(t, ds, tq{queryType: c.qt, model: c.model, from: "2026-11-01T00:00:00Z", to: "2026-11-05T00:00:00Z"})["A"]
		if res.Error == nil || res.Error.Error() != c.want {
			t.Errorf("%v: error = %v, want %q", c.model, res.Error, c.want)
		}
	}
}

func TestSummaryOnDimensionReport(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.OnJSON("SitesManager.getSitesWithAtLeastViewAccess", querySitesJSON)
	s.OnJSON("UserCountry.getCountry", `[{"label":"Germany","nb_visits":1}]`)
	ds := newQueryDS(t, s, `{}`)
	res := runQueries(t, ds, tq{queryType: "summary", model: map[string]any{"siteId": "1", "module": "UserCountry", "action": "getCountry"},
		from: "2026-11-01T00:00:00Z", to: "2026-11-05T00:00:00Z"})["A"]
	if res.Error == nil || !strings.Contains(res.Error.Error(), `use the query type "Report"`) {
		t.Errorf("error = %v", res.Error)
	}
}

func TestFutureRange(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.OnJSON("SitesManager.getSitesWithAtLeastViewAccess", querySitesJSON)
	ds := newQueryDS(t, s, `{}`)
	res := runQueries(t, ds, tq{queryType: "summary", model: map[string]any{"siteId": "1"},
		from: "2026-12-01T00:00:00Z", to: "2026-12-05T00:00:00Z"})["A"]
	if res.Error != nil || !strings.Contains(noticeTexts(res.Frames[0]), "future") {
		t.Errorf("res = %+v", res)
	}
	if countCalls(s, "VisitsSummary.get") != 0 {
		t.Error("no report call expected for a future range")
	}
}

func TestSegmentWithoutDataNotice(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.OnJSON("SitesManager.getSitesWithAtLeastViewAccess", querySitesJSON)
	s.OnJSON("VisitsSummary.get", `{"nb_visits":0,"nb_actions":0}`)
	ds := newQueryDS(t, s, `{}`)
	q := tq{queryType: "summary", model: map[string]any{"siteId": "1", "segment": "deviceType==smartphone"},
		from: "2026-11-01T00:00:00Z", to: "2026-11-05T00:00:00Z"}
	res := runQueries(t, ds, q)["A"]
	if !strings.Contains(noticeTexts(res.Frames[0]), "No data for this segment") {
		t.Errorf("notices: %s", noticeTexts(res.Frames[0]))
	}
	q.model = map[string]any{"siteId": "1"}
	res = runQueries(t, ds, q)["A"]
	if strings.Contains(noticeTexts(res.Frames[0]), "segment") {
		t.Errorf("unexpected segment notice without segment: %s", noticeTexts(res.Frames[0]))
	}
}

// Grafana's "This month" (now/M, ends after today) and "This month so far" (ends now):
// Matomo's month period covers both up to today and has unique visitors.
func TestSummaryThisMonthKeepsUniques(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.OnJSON("SitesManager.getSitesWithAtLeastViewAccess", querySitesJSON)
	s.OnJSON("VisitsSummary.get", `{"nb_visits":30,"nb_uniq_visitors":25}`)
	ds := newQueryDS(t, s, `{}`)

	res := runQueries(t, ds, tq{queryType: "summary", model: map[string]any{"siteId": "1"},
		from: "2026-10-31T23:00:00Z", to: "2026-11-30T22:59:59Z"})["A"]
	if res.Error != nil {
		t.Fatal(res.Error)
	}
	call := lastCall(t, s, "VisitsSummary.get")
	if call["period"] != "month" || call["date"] != "2026-11-01" {
		t.Errorf("period %s date %s, want month 2026-11-01", call["period"], call["date"])
	}
	if v := floatAt(t, fieldByName(t, res.Frames[0], "nb_uniq_visitors"), 0); v == nil || *v != 25 {
		t.Errorf("nb_uniq_visitors = %v", v)
	}

	res = runQueries(t, ds, tq{refID: "B", queryType: "summary", model: map[string]any{"siteId": "1"},
		from: "2026-10-31T23:00:00Z", to: "2026-11-20T10:00:00Z"})["B"]
	if res.Error != nil || floatAt(t, fieldByName(t, res.Frames[0], "nb_uniq_visitors"), 0) == nil {
		t.Errorf("so far: %v", res.Error)
	}
}

func TestProcessedMetricsRequestedForDimensionReports(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.OnJSON("SitesManager.getSitesWithAtLeastViewAccess", querySitesJSON)
	s.OnJSON("Referrers.getReferrerType", `[{"label":"Direct Entry","nb_visits":10,"bounce_rate":0.4}]`)
	ds := newQueryDS(t, s, `{}`)

	q := tq{queryType: "report", model: map[string]any{"siteId": "1", "module": "Referrers", "action": "getReferrerType",
		"metrics": []string{"nb_visits", "bounce_rate"}}, from: "2026-11-01T00:00:00Z", to: "2026-11-10T00:00:00Z"}
	if res := runQueries(t, ds, q)["A"]; res.Error != nil {
		t.Fatal(res.Error)
	}
	if got := lastCall(t, s, "Referrers.getReferrerType")["filter_add_columns_when_show_all_columns"]; got != "0" {
		t.Errorf("filter_add_columns_when_show_all_columns = %q, want 0", got)
	}

	q.model["metrics"] = []string{}
	q.from = "2026-11-02T00:00:00Z"
	runQueries(t, ds, q)
	if got, ok := lastCall(t, s, "Referrers.getReferrerType")["filter_add_columns_when_show_all_columns"]; ok {
		t.Errorf("sent for all metrics: %q", got)
	}
}
