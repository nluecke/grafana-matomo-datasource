package plugin

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"
)

const (
	defaultVisitsLimit = 20
	// maxVisitsLimit: Matomo Cloud needs ~7.5 s for 100 visits with actions.
	maxVisitsLimit = 100
	// visitsTTL caches the visit log; Matomo Cloud limits raw data queries to 8
	// concurrent requests per account.
	visitsTTL = time.Minute
)

type visitKind int

const (
	visitText visitKind = iota
	visitNumber
	visitSeconds
	visitRevenue
	visitTime
)

// visitColumn is a column of the visits table. Source is the field of
// Live.getLastVisitsDetails; columns with fromActions are derived from actionDetails.
type visitColumn struct {
	id          string
	name        string
	source      string
	kind        visitKind
	fromActions bool
	// personal columns identify a visitor or locate them; never selected by default.
	personal bool
	def      bool
}

var visitColumns = []visitColumn{
	{id: "time", name: "Time", source: "firstActionTimestamp", kind: visitTime, def: true},
	{id: "visitDuration", name: "Duration", source: "visitDuration", kind: visitSeconds, def: true},
	{id: "actions", name: "Actions", source: "actions", kind: visitNumber, def: true},
	{id: "visitorType", name: "Visitor type", source: "visitorType", def: true},
	{id: "referrerTypeName", name: "Channel", source: "referrerTypeName", def: true},
	{id: "referrerName", name: "Referrer", source: "referrerName", def: true},
	{id: "deviceType", name: "Device", source: "deviceType", def: true},
	{id: "operatingSystemName", name: "OS", source: "operatingSystemName", def: true},
	{id: "browserName", name: "Browser", source: "browserName", def: true},
	{id: "country", name: "Country", source: "country", def: true},
	{id: "goalConversions", name: "Conversions", source: "goalConversions", kind: visitNumber, def: true},
	{id: "totalEcommerceRevenue", name: "Revenue", source: "totalEcommerceRevenue", kind: visitRevenue, def: true},

	{id: "idVisit", name: "Visit ID", source: "idVisit", kind: visitNumber},
	{id: "visitCount", name: "Visit count", source: "visitCount", kind: visitNumber},
	{id: "referrerKeyword", name: "Keyword", source: "referrerKeyword"},
	{id: "language", name: "Language", source: "language"},
	{id: "deviceBrand", name: "Device brand", source: "deviceBrand"},
	{id: "deviceModel", name: "Device model", source: "deviceModel"},
	{id: "resolution", name: "Resolution", source: "resolution"},
	{id: "continent", name: "Continent", source: "continent"},
	{id: "visitEcommerceStatus", name: "Ecommerce status", source: "visitEcommerceStatus"},
	{id: "entryPageUrl", name: "Entry page", source: "actionDetails", fromActions: true},
	{id: "entryPageTitle", name: "Entry page title", source: "actionDetails", fromActions: true},
	{id: "exitPageUrl", name: "Exit page", source: "actionDetails", fromActions: true},

	{id: "visitIp", name: "IP address", source: "visitIp", personal: true},
	{id: "visitorId", name: "Visitor ID", source: "visitorId", personal: true},
	{id: "userId", name: "User ID", source: "userId", personal: true},
	{id: "region", name: "Region", source: "region", personal: true},
	{id: "city", name: "City", source: "city", personal: true},
}

func findVisitColumn(id string) (visitColumn, bool) {
	for _, c := range visitColumns {
		if c.id == id {
			return c, true
		}
	}
	return visitColumn{}, false
}

// selectVisitColumns returns the requested columns, or the default ones. Time comes first.
func selectVisitColumns(ids []string) ([]visitColumn, error) {
	var cols []visitColumn
	if len(ids) == 0 {
		for _, c := range visitColumns {
			if c.def {
				cols = append(cols, c)
			}
		}
		return cols, nil
	}
	seen := map[string]bool{"time": true}
	t, _ := findVisitColumn("time")
	cols = append(cols, t)
	for _, id := range ids {
		c, ok := findVisitColumn(id)
		if !ok {
			return nil, badQuery("Unknown visit column %q.", id)
		}
		if !seen[id] {
			seen[id] = true
			cols = append(cols, c)
		}
	}
	return cols, nil
}

func (d *Datasource) planVisits(rc reportCall, tr backend.TimeRange) *plan {
	cols, _ := selectVisitColumns(rc.q.Columns) // validated in parseQuery
	fields := []string{"lastActionTimestamp"}
	actions := false
	for _, c := range cols {
		fields = append(fields, c.source)
		actions = actions || c.fromActions
	}
	p := rc.params(PeriodRange, rc.r.Param())
	p.Set("filter_limit", strconv.Itoa(rc.q.Limit))
	// Only the needed fields: 100 visits are ~400 KB with everything, ~10 KB without.
	p.Set("showColumns", strings.Join(dedupe(fields), ","))
	if !actions {
		p.Set("doNotFetchActions", "1")
	}
	// Visits whose last action is after the start of the time range. Rounded to the
	// minute so that relative ranges ("last 6 hours") hit the cache.
	from := tr.From.Truncate(time.Minute)
	p.Set("minTimestamp", strconv.FormatInt(from.Unix(), 10))
	ttl := visitsTTL
	if d.cacheTTL() == 0 {
		ttl = 0
	}
	return &plan{method: "Live.getLastVisitsDetails", params: p, ttl: ttl,
		// Slow on large sites and Matomo Cloud: kept out of bulk requests so that it does
		// not delay the other queries.
		bulk: false,
		build: func(body []byte) (data.Frames, error) {
			var visits []*jsonObject
			if err := json.Unmarshal(body, &visits); err != nil {
				return nil, fmt.Errorf("decode visits: %w", err)
			}
			kept := visits[:0]
			for _, v := range visits {
				if last, ok := number(v.values["lastActionTimestamp"]); !ok || last <= float64(tr.To.Unix()) {
					kept = append(kept, v)
				}
			}
			f := visitsFrame(kept, cols, rc.site.Currency)
			if len(kept) == 0 {
				f.AppendNotices(data.Notice{Severity: data.NoticeSeverityInfo, Text: "No visits in this time range."})
			}
			if hasPersonal(cols) {
				f.AppendNotices(data.Notice{Severity: data.NoticeSeverityInfo, Text: "This table contains personal data " +
					"(IP address, visitor or user IDs, location). Matomo returns them only if they are tracked and not anonymised."})
			}
			return data.Frames{f}, nil
		}}
}

func dedupe(s []string) []string {
	seen := map[string]bool{}
	out := s[:0:0]
	for _, v := range s {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

func hasPersonal(cols []visitColumn) bool {
	for _, c := range cols {
		if c.personal {
			return true
		}
	}
	return false
}

func visitsFrame(visits []*jsonObject, cols []visitColumn, currency string) *data.Frame {
	f := data.NewFrame("Live.getLastVisitsDetails")
	for _, c := range cols {
		var field *data.Field
		switch c.kind {
		case visitTime:
			vals := make([]*time.Time, len(visits))
			for i, v := range visits {
				if n, ok := number(v.values[c.source]); ok {
					t := time.Unix(int64(n), 0).UTC()
					vals[i] = &t
				}
			}
			field = data.NewField(c.id, nil, vals)
		case visitNumber, visitSeconds, visitRevenue:
			vals := make([]*float64, len(visits))
			for i, v := range visits {
				vals[i] = valuePtr(v, c.source)
			}
			field = data.NewField(c.id, nil, vals)
		default:
			vals := make([]*string, len(visits))
			for i, v := range visits {
				vals[i] = visitString(v, c)
			}
			field = data.NewField(c.id, nil, vals)
		}
		cfg := &data.FieldConfig{DisplayNameFromDS: c.name}
		switch c.kind {
		case visitSeconds:
			cfg.Unit = "s"
		case visitRevenue:
			if grafanaCurrencies[currency] {
				cfg.Unit = "currency" + currency
			}
		}
		field.SetConfig(cfg)
		f.Fields = append(f.Fields, field)
	}
	return f
}

// visitString returns a text column; entry/exit pages come from the page views in
// actionDetails.
func visitString(v *jsonObject, c visitColumn) *string {
	if !c.fromActions {
		var s string
		if err := json.Unmarshal(v.values[c.source], &s); err != nil || s == "" {
			if n, ok := number(v.values[c.source]); ok {
				s = strconv.FormatFloat(n, 'f', -1, 64)
				return &s
			}
			return nil
		}
		return &s
	}
	var actions []struct {
		Type      string `json:"type"`
		URL       string `json:"url"`
		PageTitle string `json:"pageTitle"`
	}
	if json.Unmarshal(v.values["actionDetails"], &actions) != nil {
		return nil
	}
	var pages []int
	for i, a := range actions {
		if a.Type == "action" {
			pages = append(pages, i)
		}
	}
	if len(pages) == 0 {
		return nil
	}
	var s string
	switch c.id {
	case "entryPageUrl":
		s = actions[pages[0]].URL
	case "entryPageTitle":
		s = actions[pages[0]].PageTitle
	case "exitPageUrl":
		s = actions[pages[len(pages)-1]].URL
	}
	if s == "" {
		return nil
	}
	return &s
}
