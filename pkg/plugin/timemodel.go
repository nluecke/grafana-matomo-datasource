package plugin

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	// Site time zones must resolve on servers without time zone files, too.
	_ "time/tzdata"
)

// Matomo reports by calendar day in the site's time zone: `date=today`, day keys and
// archives all refer to site-local dates. These helpers map a Grafana time range (absolute
// instants) to Matomo's period/date parameters and map Matomo's period labels back to
// instants for data frames.

// Period is a Matomo period.
type Period string

const (
	PeriodDay   Period = "day"
	PeriodWeek  Period = "week"
	PeriodMonth Period = "month"
	PeriodYear  Period = "year"
	PeriodRange Period = "range"
)

const dateLayout = "2006-01-02"

// Date is a calendar date without time zone (site-local).
type Date struct {
	Year  int
	Month time.Month
	Day   int
}

// DateOf returns the calendar date of t in loc.
func DateOf(t time.Time, loc *time.Location) Date {
	y, m, d := t.In(loc).Date()
	return Date{y, m, d}
}

// ParseDate parses YYYY-MM-DD.
func ParseDate(s string) (Date, error) {
	t, err := time.Parse(dateLayout, s)
	if err != nil {
		return Date{}, err
	}
	return Date{t.Year(), t.Month(), t.Day()}, nil
}

func (d Date) String() string { return fmt.Sprintf("%04d-%02d-%02d", d.Year, d.Month, d.Day) }

// Midnight returns the start of the day in loc as an instant. On days where midnight does
// not exist (DST change at 00:00, e.g. America/Santiago) Go normalises to the first valid
// instant, which is the start of that local day.
func (d Date) Midnight(loc *time.Location) time.Time {
	return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, loc)
}

// AddDays returns the date n days later (n may be negative).
func (d Date) AddDays(n int) Date {
	t := time.Date(d.Year, d.Month, d.Day+n, 12, 0, 0, 0, time.UTC)
	return Date{t.Year(), t.Month(), t.Day()}
}

// Before reports whether d is before o.
func (d Date) Before(o Date) bool {
	if d.Year != o.Year {
		return d.Year < o.Year
	}
	if d.Month != o.Month {
		return d.Month < o.Month
	}
	return d.Day < o.Day
}

func (d Date) weekday() time.Weekday {
	return time.Date(d.Year, d.Month, d.Day, 12, 0, 0, 0, time.UTC).Weekday()
}

// daysBetween returns the number of days from a to b (b - a).
func daysBetween(a, b Date) int {
	ta := time.Date(a.Year, a.Month, a.Day, 12, 0, 0, 0, time.UTC)
	tb := time.Date(b.Year, b.Month, b.Day, 12, 0, 0, 0, time.UTC)
	return int(tb.Sub(ta).Round(24*time.Hour) / (24 * time.Hour))
}

// DateRange is an inclusive range of site-local dates.
type DateRange struct {
	Start, End Date
}

// Param formats the range for Matomo's date parameter (YYYY-MM-DD,YYYY-MM-DD).
func (r DateRange) Param() string { return r.Start.String() + "," + r.End.String() }

// Days returns the number of days in the range (inclusive).
func (r DateRange) Days() int { return daysBetween(r.Start, r.End) + 1 }

// IncludesToday reports whether the range reaches today (site-local), i.e. contains data
// that Matomo still changes.
func (r DateRange) IncludesToday(now time.Time, loc *time.Location) bool {
	return !r.End.Before(DateOf(now, loc))
}

// SiteDateRange maps a Grafana range [from, to] to the site-local dates it touches.
// `to` is treated as exclusive when it falls exactly on local midnight (an absolute range
// "…T00:00:00 to …T00:00:00" covers whole days). The end is clamped to today because
// Matomo has no data for future days. ok is false when the whole range lies in the future.
func SiteDateRange(from, to, now time.Time, loc *time.Location) (r DateRange, ok bool) {
	if to.Before(from) {
		from, to = to, from
	}
	start := DateOf(from, loc)
	end := DateOf(to, loc)
	if to.After(from) && to.In(loc).Equal(end.Midnight(loc)) {
		end = end.AddDays(-1)
	}
	if end.Before(start) {
		end = start
	}
	today := DateOf(now, loc)
	if today.Before(end) {
		end = today
	}
	if end.Before(start) {
		return DateRange{}, false
	}
	return DateRange{Start: start, End: end}, true
}

// EvolutionPeriod picks day, week or month for a time series. Granularity follows
// Grafana's interval (never finer than a day), then coarsens until the number of points
// fits maxPoints (0 = no limit). fine is true when Grafana asked for less than a day.
func EvolutionPeriod(r DateRange, interval time.Duration, maxPoints int64) (p Period, fine bool) {
	day := 24 * time.Hour
	switch {
	case interval >= 28*day:
		p = PeriodMonth
	case interval >= 7*day:
		p = PeriodWeek
	default:
		p = PeriodDay
	}
	fine = interval > 0 && interval < day
	if maxPoints > 0 {
		days := int64(r.Days())
		if p == PeriodDay && days > maxPoints {
			p = PeriodWeek
		}
		if p == PeriodWeek && days/7 > maxPoints {
			p = PeriodMonth
		}
	}
	return p, fine
}

// SummaryPeriodOf is SummaryPeriod for ranges that may end today. A range from the first
// day of a calendar week or month up to today is exactly Matomo's current week or month
// (Grafana's "This week", "This month" and "… so far"); that period has unique visitors.
func SummaryPeriodOf(r DateRange, today Date) (p Period, date string) {
	if r.End == today && r.Start != r.End {
		weekStart := r.Start.weekday() == time.Monday && r.Days() <= 7
		monthStart := r.Start.Day == 1 && r.Start.Month == r.End.Month && r.Start.Year == r.End.Year
		switch {
		case weekStart:
			return PeriodWeek, r.Start.String()
		case monthStart:
			return PeriodMonth, r.Start.String()
		}
	}
	return SummaryPeriod(r)
}

// SummaryPeriod returns period/date for one total over the range. A range that is exactly
// a day, a calendar week (Monday–Sunday, as Matomo counts) or a calendar month uses that
// period, because Matomo computes unique visitors for day/week/month but not for range or
// year (enable_processing_unique_visitors_range/_year = 0 by default).
func SummaryPeriod(r DateRange) (p Period, date string) {
	switch {
	case r.Start == r.End:
		return PeriodDay, r.Start.String()
	case r.Days() == 7 && r.Start.weekday() == time.Monday:
		return PeriodWeek, r.Start.String()
	case r.Start.Day == 1 && r.End.AddDays(1).Day == 1 && r.Start.Month == r.End.Month && r.Start.Year == r.End.Year:
		return PeriodMonth, r.Start.String()
	}
	return PeriodRange, r.Param()
}

// UniquesAvailable reports whether Matomo's default configuration computes
// nb_uniq_visitors / nb_users for the period.
func UniquesAvailable(p Period) bool {
	return p == PeriodDay || p == PeriodWeek || p == PeriodMonth
}

// PeriodStart maps a Matomo multi-period key to the start instant of that period in loc:
// "2026-11-03" (day), "2026-10-26,2026-11-01" (week), "2026-08" (month), "2026" (year).
func PeriodStart(key string, loc *time.Location) (time.Time, error) {
	first, _, _ := strings.Cut(key, ",")
	var d Date
	switch len(first) {
	case len("2006-01-02"):
		var err error
		if d, err = ParseDate(first); err != nil {
			return time.Time{}, fmt.Errorf("period key %q: %w", key, err)
		}
	case len("2006-01"):
		t, err := time.Parse("2006-01", first)
		if err != nil {
			return time.Time{}, fmt.Errorf("period key %q: %w", key, err)
		}
		d = Date{t.Year(), t.Month(), 1}
	case len("2006"):
		t, err := time.Parse("2006", first)
		if err != nil {
			return time.Time{}, fmt.Errorf("period key %q: %w", key, err)
		}
		d = Date{t.Year(), time.January, 1}
	default:
		return time.Time{}, fmt.Errorf("unknown period key %q", key)
	}
	return d.Midnight(loc).UTC(), nil
}

// LoadSiteLocation resolves a Matomo site time zone. Matomo stores IANA names
// ("Europe/Berlin") or fixed offsets ("UTC+5.5", "UTC-3", "UTC").
func LoadSiteLocation(tz string) (*time.Location, error) {
	if tz == "" || tz == "UTC" {
		return time.UTC, nil
	}
	if rest, ok := strings.CutPrefix(tz, "UTC"); ok {
		hours, err := strconv.ParseFloat(rest, 64)
		if err != nil || (rest[0] != '+' && rest[0] != '-') || hours < -14 || hours > 14 {
			return nil, fmt.Errorf("unknown time zone %q", tz)
		}
		return time.FixedZone(tz, int(hours*3600)), nil
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil, fmt.Errorf("unknown time zone %q", tz)
	}
	return loc, nil
}
