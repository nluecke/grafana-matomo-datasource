package plugin

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/data"
)

// jsonObject is a JSON object with its key order preserved (Matomo orders report columns
// meaningfully: nb_visits before nb_actions …).
type jsonObject struct {
	keys   []string
	values map[string]json.RawMessage
}

func (o *jsonObject) UnmarshalJSON(b []byte) error {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return fmt.Errorf("not an object")
	}
	o.values = map[string]json.RawMessage{}
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return err
		}
		k, _ := kt.(string)
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return err
		}
		if _, dup := o.values[k]; !dup {
			o.keys = append(o.keys, k)
		}
		o.values[k] = v
	}
	_, err = dec.Token()
	return err
}

// jsonKind returns '{', '[', or 0 for scalars.
func jsonKind(b []byte) byte {
	b = bytes.TrimSpace(b)
	if len(b) > 0 && (b[0] == '{' || b[0] == '[') {
		return b[0]
	}
	return 0
}

// isEmptyList reports `[]`, which Matomo sends for periods without data inside a
// multi-period result.
func isEmptyList(b []byte) bool {
	return bytes.Equal(bytes.Join(bytes.Fields(b), nil), []byte("[]"))
}

// number parses a metric value sent as JSON number or numeric string ("47" with flat=1).
func number(b json.RawMessage) (float64, bool) {
	b = bytes.TrimSpace(b)
	if len(b) == 0 {
		return 0, false
	}
	s := string(b)
	if b[0] == '"' {
		var err error
		if s, err = strconv.Unquote(s); err != nil {
			return 0, false
		}
		s = strings.TrimSpace(s)
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return f, true
}

// nonMetricColumns are numeric columns of report rows that are not metrics.
var nonMetricColumns = map[string]bool{
	"idsubdatatable": true, "level": true, "is_aggregate": true, "idsite": true,
	"idgoal": true, "idvisit": true, "isSummaryRow": true,
}

// metricColumns returns the metrics to show: the requested ones, or every numeric
// column in response order.
func metricColumns(requested []string, objs ...*jsonObject) []string {
	if len(requested) > 0 {
		return requested
	}
	seen := map[string]bool{}
	var out []string
	for _, o := range objs {
		for _, k := range o.keys {
			if seen[k] || nonMetricColumns[k] || k == "label" {
				continue
			}
			if _, ok := number(o.values[k]); ok {
				seen[k] = true
				out = append(out, k)
			}
		}
	}
	return out
}

// isNonAdditive reports metrics that are ratios, averages or distinct counts. For a
// period without data they are null, not 0, and they must never be summed.
func isNonAdditive(metric string) bool {
	switch {
	case strings.Contains(metric, "rate"),
		strings.HasPrefix(metric, "avg_"),
		strings.Contains(metric, "_per_"),
		strings.Contains(metric, "uniq"),
		metric == "nb_users",
		strings.HasPrefix(metric, "max_"):
		return true
	}
	return false
}

// isUniqueMetric reports distinct counts that Matomo does not compute for range/year.
func isUniqueMetric(metric string) bool {
	return metric == "nb_uniq_visitors" || metric == "nb_users"
}

// grafanaCurrencies are currency codes with a matching Grafana unit (currencyXXX).
var grafanaCurrencies = map[string]bool{
	"USD": true, "GBP": true, "EUR": true, "JPY": true, "RUB": true, "UAH": true, "BRL": true,
	"DKK": true, "ISK": true, "NOK": true, "SEK": true, "CZK": true, "CHF": true, "PLN": true,
	"BTC": true, "ZAR": true, "INR": true, "KRW": true, "IDR": true, "PHP": true, "VND": true,
	"TRY": true, "MYR": true, "XPF": true, "BGN": true, "PYG": true, "UYU": true, "ILS": true,
}

// unitFor maps Matomo metrics to Grafana units. With format_metrics=0 Matomo returns
// rates as fractions (0.42) and durations in seconds.
func unitFor(metric, currency string) string {
	switch {
	case strings.Contains(metric, "rate"):
		return "percentunit"
	case strings.HasPrefix(metric, "avg_time"), strings.HasPrefix(metric, "sum_time"),
		metric == "sum_visit_length", strings.HasSuffix(metric, "_time_spent"),
		strings.HasSuffix(metric, "_seconds"), metric == "avg_time_on_site":
		return "s"
	case strings.Contains(metric, "revenue"), metric == "avg_order_revenue", metric == "items_revenue":
		if grafanaCurrencies[currency] {
			return "currency" + currency
		}
	}
	return ""
}

func metricField(name, currency string, values []*float64) *data.Field {
	f := data.NewField(name, nil, values)
	if u := unitFor(name, currency); u != "" {
		f.SetConfig(&data.FieldConfig{Unit: u})
	}
	return f
}

func valuePtr(o *jsonObject, metric string) *float64 {
	if o == nil {
		return nil
	}
	v, ok := number(o.values[metric])
	if !ok {
		return nil
	}
	return &v
}

// missingMetrics returns the requested metrics that none of the objects contains.
func missingMetrics(metrics []string, objs ...*jsonObject) []string {
	var out []string
	for _, m := range metrics {
		found := false
		for _, o := range objs {
			if _, ok := o.values[m]; ok {
				found = true
				break
			}
		}
		if !found {
			out = append(out, m)
		}
	}
	return out
}

// summaryFrame builds a one-row frame with one field per metric.
func summaryFrame(name string, obj *jsonObject, metrics []string, currency string) *data.Frame {
	fields := make([]*data.Field, 0, len(metrics))
	for _, m := range metrics {
		fields = append(fields, metricField(m, currency, []*float64{valuePtr(obj, m)}))
	}
	return data.NewFrame(name, fields...)
}

// reportFrame builds a table: label column plus one column per metric.
func reportFrame(name string, rows []*jsonObject, metrics []string, currency string) *data.Frame {
	labels := make([]string, len(rows))
	for i, r := range rows {
		labels[i] = rowLabel(r)
	}
	fields := []*data.Field{data.NewField("label", nil, labels)}
	for _, m := range metrics {
		vals := make([]*float64, len(rows))
		for i, r := range rows {
			vals[i] = valuePtr(r, m)
		}
		fields = append(fields, metricField(m, currency, vals))
	}
	return data.NewFrame(name, fields...)
}

func rowLabel(r *jsonObject) string {
	var s string
	if err := json.Unmarshal(r.values["label"], &s); err == nil {
		return s
	}
	if v, ok := number(r.values["label"]); ok {
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return ""
}

// periodPoint is one period of a multi-period result.
type periodPoint struct {
	t     time.Time
	empty bool
	obj   *jsonObject   // report without dimension
	rows  []*jsonObject // report with dimension
}

// parseEvolution decodes {"<period key>": {…} | [rows] | []} into points sorted by time.
func parseEvolution(body []byte, loc *time.Location) ([]periodPoint, error) {
	var top jsonObject
	if err := json.Unmarshal(body, &top); err != nil {
		return nil, fmt.Errorf("unexpected evolution response: %w", err)
	}
	points := make([]periodPoint, 0, len(top.keys))
	for _, k := range top.keys {
		t, err := PeriodStart(k, loc)
		if err != nil {
			return nil, err
		}
		raw := top.values[k]
		p := periodPoint{t: t}
		switch jsonKind(raw) {
		case '{':
			p.obj = &jsonObject{}
			if err := json.Unmarshal(raw, p.obj); err != nil {
				return nil, err
			}
		case '[':
			if isEmptyList(raw) {
				p.empty = true
				break
			}
			if err := json.Unmarshal(raw, &p.rows); err != nil {
				return nil, fmt.Errorf("unexpected rows in period %s: %w", k, err)
			}
		default:
			return nil, fmt.Errorf("unexpected value for period %s", k)
		}
		points = append(points, p)
	}
	sort.SliceStable(points, func(i, j int) bool { return points[i].t.Before(points[j].t) })
	return points, nil
}

// evolutionFrame builds a wide time series for a report without dimension. Empty periods
// are 0 for additive metrics and null for ratios/averages/uniques.
func evolutionFrame(name string, points []periodPoint, metrics []string, currency string) *data.Frame {
	times := make([]time.Time, len(points))
	for i, p := range points {
		times[i] = p.t
	}
	fields := []*data.Field{data.NewField("time", nil, times)}
	for _, m := range metrics {
		vals := make([]*float64, len(points))
		for i, p := range points {
			vals[i] = valuePtr(p.obj, m)
			if vals[i] == nil && (p.empty || p.obj != nil) && !isNonAdditive(m) {
				zero := 0.0
				vals[i] = &zero
			}
		}
		fields = append(fields, metricField(m, currency, vals))
	}
	return data.NewFrame(name, fields...)
}

// evolutionRowFrames builds one time series frame per dimension value (label) for a report
// with dimension. Labels are ranked by the first metric summed over the periods (only for
// ranking; additive or not, the values themselves are never summed), keeping the top
// limit. A label missing in a period has no row there: 0 for additive metrics. When the
// period has rowLimit rows (the requested filter_limit), Matomo may have cut the label off:
// null, and gaps is true.
func evolutionRowFrames(name string, points []periodPoint, metrics []string, limit, rowLimit int, currency string) (frames data.Frames, gaps bool) {
	type series struct {
		label string
		rank  float64
		order int
		byIdx map[int]*jsonObject
	}
	byLabel := map[string]*series{}
	var all []*series
	for i, p := range points {
		for _, r := range p.rows {
			l := rowLabel(r)
			s, ok := byLabel[l]
			if !ok {
				s = &series{label: l, order: len(all), byIdx: map[int]*jsonObject{}}
				byLabel[l] = s
				all = append(all, s)
			}
			s.byIdx[i] = r
			if len(metrics) > 0 {
				if v, ok := number(r.values[metrics[0]]); ok {
					s.rank += v
				}
			}
		}
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].rank != all[j].rank {
			return all[i].rank > all[j].rank
		}
		return all[i].order < all[j].order
	})
	if len(all) > limit {
		all = all[:limit]
	}

	times := make([]time.Time, len(points))
	for i, p := range points {
		times[i] = p.t
	}
	frames = make(data.Frames, 0, len(all))
	for _, s := range all {
		fields := []*data.Field{data.NewField("time", nil, times)}
		for _, m := range metrics {
			vals := make([]*float64, len(points))
			for i, p := range points {
				if s.byIdx[i] == nil && len(p.rows) >= rowLimit {
					gaps = true
					continue
				}
				vals[i] = valuePtr(s.byIdx[i], m)
				if vals[i] == nil && !isNonAdditive(m) {
					zero := 0.0
					vals[i] = &zero
				}
			}
			f := metricField(m, currency, vals)
			f.Labels = data.Labels{"label": s.label}
			// Legend: "Germany" for one metric, "nb_visits Germany" for several. Grafana
			// would show "nb_visits Germany" in both cases.
			if len(metrics) == 1 {
				if f.Config == nil {
					f.Config = &data.FieldConfig{}
				}
				f.Config.DisplayNameFromDS = s.label
			}
			fields = append(fields, f)
		}
		frames = append(frames, data.NewFrame(name, fields...))
	}
	return frames, gaps
}
