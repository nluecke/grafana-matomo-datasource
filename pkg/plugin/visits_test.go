package plugin

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/nluecke/grafana-matomo-datasource/pkg/matomo/matomotest"
)

// Synthetic visits (documentation IP range, made-up ids); newest first like Matomo.
const visitsJSON = `[
 {"lastActionTimestamp":1795164300,"firstActionTimestamp":1795164000,"visitDuration":300,"actions":3,
  "visitorType":"returning","referrerTypeName":"Search Engines","referrerName":"Example Search","deviceType":"Smartphone",
  "operatingSystemName":"iOS","browserName":"Mobile Safari","country":"Germany","goalConversions":1,
  "totalEcommerceRevenue":"49.90","visitIp":"192.0.2.0","visitorId":"0123456789abcdef",
  "actionDetails":[{"type":"action","url":"https://shop.example.com/","pageTitle":"Home"},
   {"type":"goal"},{"type":"action","url":"https://shop.example.com/checkout/thank-you","pageTitle":"Thanks"}]},
 {"lastActionTimestamp":1795160400,"firstActionTimestamp":1795160390,"visitDuration":0,"actions":1,
  "visitorType":"new","referrerTypeName":"Direct Entry","referrerName":"","deviceType":"Desktop",
  "operatingSystemName":"Windows","browserName":"Chrome","country":"Austria","goalConversions":0,"totalEcommerceRevenue":0}
]`

func TestVisitsDefaultColumnsWithoutPersonalData(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.OnJSON("SitesManager.getSitesWithAtLeastViewAccess", querySitesJSON)
	s.OnJSON("Live.getLastVisitsDetails", visitsJSON)
	ds := newQueryDS(t, s, `{"cacheTtlSeconds":300}`)

	res := runQueries(t, ds, tq{queryType: "visits", model: map[string]any{"siteId": "1"},
		from: "2026-11-20T06:00:30Z", to: "2026-11-20T10:00:00Z"})["A"]
	if res.Error != nil {
		t.Fatal(res.Error)
	}
	call := lastCall(t, s, "Live.getLastVisitsDetails")
	for k, want := range map[string]string{
		"period": "range", "date": "2026-11-20,2026-11-20", "filter_limit": "20", "doNotFetchActions": "1",
		"minTimestamp": "1795154400", // 06:00:00, rounded down to the minute
	} {
		if call[k] != want {
			t.Errorf("%s = %q, want %q", k, call[k], want)
		}
	}
	for _, personal := range []string{"visitIp", "visitorId", "userId", "city", "actionDetails"} {
		if strings.Contains(call["showColumns"], personal) {
			t.Errorf("showColumns %q contains %s", call["showColumns"], personal)
		}
	}

	f := res.Frames[0]
	if f.Rows() != 2 || f.Fields[0].Name != "time" {
		t.Fatalf("rows %d, first field %s", f.Rows(), f.Fields[0].Name)
	}
	if got := *f.Fields[0].At(0).(*time.Time); !got.Equal(time.Unix(1795164000, 0)) {
		t.Errorf("time = %v", got)
	}
	for _, name := range []string{"visitIp", "visitorId"} {
		if fld, _ := f.FieldByName(name); fld != nil {
			t.Errorf("personal field %s returned by default", name)
		}
	}
	rev := fieldByName(t, f, "totalEcommerceRevenue")
	if v := floatAt(t, rev, 0); v == nil || *v != 49.9 || rev.Config.Unit != "currencyEUR" {
		t.Errorf("revenue = %v unit %q", v, rev.Config.Unit)
	}
	if fieldByName(t, f, "visitDuration").Config.Unit != "s" || fieldByName(t, f, "deviceType").Config.DisplayNameFromDS != "Device" {
		t.Error("field config")
	}
	if ref := fieldByName(t, f, "referrerName").At(1).(*string); ref != nil {
		t.Errorf("empty referrer = %q, want null", *ref)
	}
	if strings.Contains(noticeTexts(f), "personal") {
		t.Error("personal data notice without personal columns")
	}

	// Cached for a minute.
	runQueries(t, ds, tq{queryType: "visits", model: map[string]any{"siteId": "1"},
		from: "2026-11-20T06:00:50Z", to: "2026-11-20T10:00:00Z"})
	if n := countCalls(s, "Live.getLastVisitsDetails"); n != 1 {
		t.Errorf("calls = %d, want 1 (cached)", n)
	}
}

func TestVisitsSelectedColumns(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.OnJSON("SitesManager.getSitesWithAtLeastViewAccess", querySitesJSON)
	s.OnJSON("Live.getLastVisitsDetails", visitsJSON)
	ds := newQueryDS(t, s, `{}`)

	res := runQueries(t, ds, tq{queryType: "visits", model: map[string]any{"siteId": "1", "limit": 50,
		"columns": []string{"entryPageUrl", "exitPageUrl", "entryPageTitle", "visitIp"}},
		from: "2026-11-20T00:00:00Z", to: "2026-11-20T08:30:00Z"})["A"]
	if res.Error != nil {
		t.Fatal(res.Error)
	}
	call := lastCall(t, s, "Live.getLastVisitsDetails")
	if call["doNotFetchActions"] != "" || !strings.Contains(call["showColumns"], "actionDetails") || call["filter_limit"] != "50" {
		t.Errorf("call = %v", call)
	}
	f := res.Frames[0]
	// The first visit's last action (08:45) is after the end of the range.
	if f.Rows() != 1 {
		t.Fatalf("rows = %d, want 1", f.Rows())
	}
	var names []string
	for _, fld := range f.Fields {
		names = append(names, fld.Name)
	}
	if strings.Join(names, ",") != "time,entryPageUrl,exitPageUrl,entryPageTitle,visitIp" {
		t.Errorf("fields = %v", names)
	}
	if !strings.Contains(noticeTexts(f), "personal data") {
		t.Error("missing personal data notice")
	}

	res = runQueries(t, ds, tq{queryType: "visits", model: map[string]any{"siteId": "1",
		"columns": []string{"entryPageUrl", "exitPageUrl", "entryPageTitle"}},
		from: "2026-11-20T00:00:00Z", to: "2026-11-20T10:00:00Z"})["A"]
	f = res.Frames[0]
	for name, want := range map[string]string{
		"entryPageUrl": "https://shop.example.com/", "exitPageUrl": "https://shop.example.com/checkout/thank-you",
		"entryPageTitle": "Home",
	} {
		if got := fieldByName(t, f, name).At(0).(*string); got == nil || *got != want {
			t.Errorf("%s = %v, want %q", name, got, want)
		}
	}
}

func TestAnnotations(t *testing.T) {
	s := matomotest.New()
	defer s.Close()
	s.OnJSON("SitesManager.getSitesWithAtLeastViewAccess", querySitesJSON)
	s.OnJSON("Annotations.getAll", `[[`+
		`{"id":4,"idsite":1,"date":"2026-11-10","note":"Release 2.4 &amp; newsletter","starred":1,"user":"admin","idNote":4},`+
		`{"id":2,"idsite":1,"date":"2026-10-25","note":"Campaign start","starred":0,"user":"admin","idNote":2}]]`)
	ds := newQueryDS(t, s, `{}`)

	q := tq{queryType: "annotations", model: map[string]any{"siteId": "1"}, from: "2026-10-01T00:00:00Z", to: "2026-11-20T10:00:00Z"}
	res := runQueries(t, ds, q)["A"]
	if res.Error != nil {
		t.Fatal(res.Error)
	}
	call := lastCall(t, s, "Annotations.getAll")
	if call["period"] != "range" || call["date"] != "2026-10-01,2026-11-20" {
		t.Errorf("call = %v", call)
	}
	f := res.Frames[0]
	if f.Rows() != 2 {
		t.Fatalf("rows = %d", f.Rows())
	}
	// Sorted by time; days start at midnight in the site's time zone (CEST / CET).
	wantTimes := []string{"2026-10-24T22:00:00Z", "2026-11-09T23:00:00Z"}
	for i, want := range wantTimes {
		if got := fieldByName(t, f, "time").At(i).(time.Time); !got.Equal(utc(want)) {
			t.Errorf("time[%d] = %v, want %s", i, got, want)
		}
	}
	if got := fieldByName(t, f, "text").At(1).(string); got != "Release 2.4 & newsletter" {
		t.Errorf("text = %q", got)
	}
	if got := fieldByName(t, f, "tags").At(1).(string); got != "Matomo,starred" {
		t.Errorf("tags = %q", got)
	}
	for _, name := range []string{"id", "login"} {
		if fld, _ := f.FieldByName(name); fld != nil {
			t.Errorf("field %s must not be set", name)
		}
	}

	q.model["starredOnly"] = true
	f = runQueries(t, ds, q)["A"].Frames[0]
	if f.Rows() != 1 || fieldByName(t, f, "text").At(0).(string) != "Release 2.4 & newsletter" {
		t.Errorf("starred only: %d rows", f.Rows())
	}
}

func TestParseAnnotationsObjectForm(t *testing.T) {
	notes, err := parseAnnotations([]byte(`{"1":[{"date":"2026-11-10","note":"a","starred":"1"}]}`))
	if err != nil || len(notes) != 1 || notes[0].Starred.String() != "1" {
		t.Fatalf("notes = %+v, %v", notes, err)
	}
	if _, err := parseAnnotations([]byte(`"x"`)); err == nil {
		t.Error("want error for a string")
	}
}

// The editor's column list (src/types.ts) must match the backend's.
func TestVisitColumnsInSyncWithFrontend(t *testing.T) {
	src, err := os.ReadFile("../../src/types.ts")
	if err != nil {
		t.Fatal(err)
	}
	block := string(src)
	start := strings.Index(block, "export const VISIT_COLUMNS")
	if start < 0 {
		t.Fatal("VISIT_COLUMNS not found")
	}
	block = block[start : start+strings.Index(block[start:], "];")]
	entry := regexp.MustCompile(`\{ id: '(\w+)', name: '([^']+)'(, default: true)?(, actions: true)?(, personal: true)? \}`)
	var got []string
	for _, m := range entry.FindAllStringSubmatch(block, -1) {
		got = append(got, fmt.Sprintf("%s|%s|%v|%v|%v", m[1], m[2], m[3] != "", m[4] != "", m[5] != ""))
	}
	var want []string
	for _, c := range visitColumns[1:] { // time is always included
		want = append(want, fmt.Sprintf("%s|%s|%v|%v|%v", c.id, c.name, c.def, c.fromActions, c.personal))
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("src/types.ts VISIT_COLUMNS:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
