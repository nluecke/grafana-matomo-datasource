package plugin

import (
	"testing"
	"time"
)

func mustLoc(t *testing.T, tz string) *time.Location {
	t.Helper()
	loc, err := LoadSiteLocation(tz)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func utc(s string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestSiteDateRange(t *testing.T) {
	berlin := mustLoc(t, "Europe/Berlin")
	kolkata := mustLoc(t, "Asia/Kolkata")
	ny := mustLoc(t, "America/New_York")
	now := utc("2026-11-20T10:00:00Z")

	tests := []struct {
		name      string
		from, to  string
		loc       *time.Location
		want      string
		wantOK    bool
		inclToday bool
	}{
		{name: "last 7 days Berlin", from: "2026-11-13T10:00:00Z", to: "2026-11-20T10:00:00Z", loc: berlin,
			want: "2026-11-13,2026-11-20", wantOK: true, inclToday: true},
		{name: "UTC evening is next day in Kolkata", from: "2026-11-05T21:40:00Z", to: "2026-11-05T21:40:00Z", loc: kolkata,
			want: "2026-11-06,2026-11-06", wantOK: true},
		{name: "UTC evening is same day in New York", from: "2026-11-05T21:40:00Z", to: "2026-11-05T21:41:00Z", loc: ny,
			want: "2026-11-05,2026-11-05", wantOK: true},
		{name: "absolute whole days, to at local midnight is exclusive", from: "2026-10-31T23:00:00Z", to: "2026-11-07T23:00:00Z", loc: berlin,
			want: "2026-11-01,2026-11-07", wantOK: true},
		{name: "Grafana rounded range ends 23:59:59.999 local", from: "2026-10-31T23:00:00Z", to: "2026-11-07T22:59:59.999Z", loc: berlin,
			want: "2026-11-01,2026-11-07", wantOK: true},
		{name: "DST day Berlin (25 h)", from: "2026-10-24T22:00:00Z", to: "2026-10-25T23:00:00Z", loc: berlin,
			want: "2026-10-25,2026-10-25", wantOK: true},
		{name: "end in the future is clamped to today", from: "2026-11-18T00:00:00Z", to: "2026-12-31T00:00:00Z", loc: berlin,
			want: "2026-11-18,2026-11-20", wantOK: true, inclToday: true},
		{name: "range entirely in the future", from: "2026-12-01T00:00:00Z", to: "2026-12-31T00:00:00Z", loc: berlin,
			wantOK: false},
		{name: "from == to at midnight stays one day", from: "2026-11-01T23:00:00Z", to: "2026-11-01T23:00:00Z", loc: berlin,
			want: "2026-11-02,2026-11-02", wantOK: true},
		{name: "swapped bounds", from: "2026-11-10T12:00:00Z", to: "2026-11-08T12:00:00Z", loc: berlin,
			want: "2026-11-08,2026-11-10", wantOK: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, ok := SiteDateRange(utc(tt.from), utc(tt.to), now, tt.loc)
			if ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v (%v)", ok, tt.wantOK, r)
			}
			if !ok {
				return
			}
			if got := r.Param(); got != tt.want {
				t.Errorf("range = %s, want %s", got, tt.want)
			}
			if got := r.IncludesToday(now, tt.loc); got != tt.inclToday {
				t.Errorf("IncludesToday = %v, want %v", got, tt.inclToday)
			}
		})
	}
}

func TestPeriodStart(t *testing.T) {
	berlin := mustLoc(t, "Europe/Berlin")
	kolkata := mustLoc(t, "Asia/Kolkata")
	ny := mustLoc(t, "America/New_York")
	tests := []struct {
		key  string
		loc  *time.Location
		want string
	}{
		// DST change Europe/Berlin on 2026-10-25: day before starts 22:00Z, day after 23:00Z.
		{"2026-10-25", berlin, "2026-10-24T22:00:00Z"},
		{"2026-10-26", berlin, "2026-10-25T23:00:00Z"},
		{"2026-03-29", berlin, "2026-03-28T23:00:00Z"},
		{"2026-03-30", berlin, "2026-03-29T22:00:00Z"},
		// America/New_York DST end 2026-11-01.
		{"2026-11-01", ny, "2026-11-01T04:00:00Z"},
		{"2026-11-02", ny, "2026-11-02T05:00:00Z"},
		{"2026-11-06", kolkata, "2026-11-05T18:30:00Z"},
		{"2026-10-26,2026-11-01", berlin, "2026-10-25T23:00:00Z"},
		{"2026-08", berlin, "2026-07-31T22:00:00Z"},
		{"2026", berlin, "2025-12-31T23:00:00Z"},
		{"2026-11-06", mustLoc(t, "UTC+5.5"), "2026-11-05T18:30:00Z"},
		{"2026-11-06", mustLoc(t, "UTC-3"), "2026-11-06T03:00:00Z"},
	}
	for _, tt := range tests {
		got, err := PeriodStart(tt.key, tt.loc)
		if err != nil {
			t.Fatalf("%s: %v", tt.key, err)
		}
		if got.Format(time.RFC3339) != tt.want {
			t.Errorf("PeriodStart(%q, %s) = %s, want %s", tt.key, tt.loc, got.Format(time.RFC3339), tt.want)
		}
	}
	for _, bad := range []string{"", "yesterday", "2026-13-01", "26-11-01", "2026-11-1"} {
		if _, err := PeriodStart(bad, berlin); err == nil {
			t.Errorf("PeriodStart(%q): want error", bad)
		}
	}
}

func TestEvolutionPeriod(t *testing.T) {
	d := 24 * time.Hour
	r90 := DateRange{Date{2026, 8, 23}, Date{2026, 11, 20}}
	r3y := DateRange{Date{2023, 11, 21}, Date{2026, 11, 20}}
	tests := []struct {
		name      string
		r         DateRange
		interval  time.Duration
		maxPoints int64
		want      Period
		wantFine  bool
	}{
		{"hourly interval → day with notice", r90, time.Hour, 1000, PeriodDay, true},
		{"daily", r90, d, 1000, PeriodDay, false},
		{"weekly interval", r90, 7 * d, 1000, PeriodWeek, false},
		{"monthly interval", r3y, 30 * d, 1000, PeriodMonth, false},
		{"too many days for maxPoints → week", r3y, d, 500, PeriodWeek, false},
		{"too many weeks for maxPoints → month", r3y, d, 100, PeriodMonth, false},
		{"no limit", r3y, d, 0, PeriodDay, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, fine := EvolutionPeriod(tt.r, tt.interval, tt.maxPoints)
			if p != tt.want || fine != tt.wantFine {
				t.Errorf("got %s/%v, want %s/%v", p, fine, tt.want, tt.wantFine)
			}
		})
	}
}

func TestSummaryPeriod(t *testing.T) {
	tests := []struct {
		r        DateRange
		wantP    Period
		wantDate string
	}{
		{DateRange{Date{2026, 11, 20}, Date{2026, 11, 20}}, PeriodDay, "2026-11-20"},
		{DateRange{Date{2026, 11, 9}, Date{2026, 11, 15}}, PeriodWeek, "2026-11-09"},              // Monday–Sunday
		{DateRange{Date{2026, 11, 10}, Date{2026, 11, 16}}, PeriodRange, "2026-11-10,2026-11-16"}, // 7 days, not a calendar week
		{DateRange{Date{2026, 10, 1}, Date{2026, 10, 31}}, PeriodMonth, "2026-10-01"},
		{DateRange{Date{2026, 2, 1}, Date{2026, 2, 28}}, PeriodMonth, "2026-02-01"},
		{DateRange{Date{2026, 11, 1}, Date{2026, 11, 20}}, PeriodRange, "2026-11-01,2026-11-20"}, // month to date
		{DateRange{Date{2026, 1, 1}, Date{2026, 12, 31}}, PeriodRange, "2026-01-01,2026-12-31"},  // year: no uniques either
		{DateRange{Date{2026, 8, 23}, Date{2026, 11, 20}}, PeriodRange, "2026-08-23,2026-11-20"},
	}
	for _, tt := range tests {
		p, date := SummaryPeriod(tt.r)
		if p != tt.wantP || date != tt.wantDate {
			t.Errorf("SummaryPeriod(%s) = %s %s, want %s %s", tt.r.Param(), p, date, tt.wantP, tt.wantDate)
		}
	}
	if !UniquesAvailable(PeriodWeek) || UniquesAvailable(PeriodRange) || UniquesAvailable(PeriodYear) {
		t.Error("UniquesAvailable mismatch")
	}
}

func TestSummaryPeriodToDate(t *testing.T) {
	today := Date{2026, 11, 20} // a Friday
	tests := []struct {
		name     string
		r        DateRange
		wantP    Period
		wantDate string
	}{
		{"this month (so far)", DateRange{Date{2026, 11, 1}, today}, PeriodMonth, "2026-11-01"},
		{"this week (so far)", DateRange{Date{2026, 11, 16}, today}, PeriodWeek, "2026-11-16"},
		{"week from Sunday", DateRange{Date{2026, 11, 15}, today}, PeriodRange, "2026-11-15,2026-11-20"},
		{"month to yesterday", DateRange{Date{2026, 11, 1}, Date{2026, 11, 19}}, PeriodRange, "2026-11-01,2026-11-19"},
		{"from last month", DateRange{Date{2026, 10, 1}, today}, PeriodRange, "2026-10-01,2026-11-20"},
		{"today", DateRange{today, today}, PeriodDay, "2026-11-20"},
		{"whole last month", DateRange{Date{2026, 10, 1}, Date{2026, 10, 31}}, PeriodMonth, "2026-10-01"},
	}
	for _, tt := range tests {
		p, date := SummaryPeriodOf(tt.r, today)
		if p != tt.wantP || date != tt.wantDate {
			t.Errorf("%s: got %s %s, want %s %s", tt.name, p, date, tt.wantP, tt.wantDate)
		}
	}
}

func TestLoadSiteLocation(t *testing.T) {
	for _, tz := range []string{"", "UTC", "Europe/Berlin", "UTC+5.5", "UTC-3", "UTC+12.75", "UTC+14"} {
		if _, err := LoadSiteLocation(tz); err != nil {
			t.Errorf("%q: %v", tz, err)
		}
	}
	for _, tz := range []string{"Mars/Olympus", "UTC+", "UTC+15", "UTC5", "UTC+5x"} {
		if _, err := LoadSiteLocation(tz); err == nil {
			t.Errorf("%q: want error", tz)
		}
	}
	loc := mustLoc(t, "UTC+5.75")
	if _, off := time.Date(2026, 1, 1, 0, 0, 0, 0, loc).Zone(); off != 5*3600+45*60 {
		t.Errorf("UTC+5.75 offset = %d", off)
	}
}

func TestDateHelpers(t *testing.T) {
	if got := (Date{2026, 12, 31}).AddDays(1); got != (Date{2027, 1, 1}) {
		t.Errorf("AddDays = %v", got)
	}
	r := DateRange{Date{2026, 10, 1}, Date{2026, 10, 31}}
	if r.Days() != 31 {
		t.Errorf("Days = %d", r.Days())
	}
	// 25-hour DST day must not break day counting.
	if n := (DateRange{Date{2026, 10, 24}, Date{2026, 10, 26}}).Days(); n != 3 {
		t.Errorf("Days over DST = %d", n)
	}
}
