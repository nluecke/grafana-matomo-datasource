package plugin

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Query types. Must stay in sync with QueryType in src/types.ts.
const (
	QueryTypeReport      = "report"
	QueryTypeEvolution   = "evolution"
	QueryTypeSummary     = "summary"
	QueryTypeLive        = "live"
	QueryTypeVisits      = "visits"
	QueryTypeAnnotations = "annotations"
)

const (
	defaultReportLimit   = 10
	maxReportLimit       = 1000
	defaultEvolutionRows = 5
	maxEvolutionRows     = 20
	defaultLiveMinutes   = 30
	maxLiveMinutes       = 2880
	maxSegmentLength     = 4096
	maxMetrics           = 50
	maxReportParams      = 5
	maxColumns           = 50
	defaultReportModule  = "VisitsSummary"
	defaultReportAction  = "get"
	periodAuto           = "auto"
)

// queryModel is the JSON model of one query. Must stay in sync with MatomoQuery in
// src/types.ts.
type queryModel struct {
	QueryType string `json:"queryType"`
	// SiteID is a Matomo site id; template variables are resolved by the frontend.
	SiteID string `json:"siteId"`

	// Report selection (report, evolution, summary), as in API.getReportMetadata.
	Module     string         `json:"module"`
	Action     string         `json:"action"`
	Parameters map[string]any `json:"parameters"`
	// Metrics to return; empty = all numeric columns of the report.
	Metrics []string `json:"metrics"`
	Segment string   `json:"segment"`

	// Limit is the number of rows of a report (report) or of series per dimension
	// value (evolution of a report with a dimension).
	Limit int  `json:"limit"`
	Flat  bool `json:"flat"`
	// Period for evolution: auto (from the panel interval), day, week or month.
	Period string `json:"period"`

	// LastMinutes for live.
	LastMinutes int `json:"lastMinutes"`

	// Columns of the visits table; empty = columns without personal data.
	Columns []string `json:"columns"`
	// StarredOnly limits annotations to starred ones.
	StarredOnly bool `json:"starredOnly"`
}

var (
	identifier = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]{0,63}$`)
	// Report parameters from API.getReportMetadata are ids: idGoal, idDimension,
	// idCampaignDimensionCombination, idCustomReport, …
	reportParamKey   = regexp.MustCompile(`^id[A-Z][A-Za-z]{0,63}$`)
	reportParamValue = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
	metricName       = regexp.MustCompile(`^[A-Za-z0-9_.:=-]{1,128}$`)
)

// queryError is an error caused by the query itself; its message is shown to the user.
type queryError struct{ msg string }

func (e *queryError) Error() string { return e.msg }

func badQuery(format string, args ...any) error { return &queryError{fmt.Sprintf(format, args...)} }

func parseQuery(raw json.RawMessage, queryType string) (*queryModel, error) {
	q := &queryModel{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, q); err != nil {
			return nil, badQuery("Invalid query: %v.", err)
		}
	}
	if queryType != "" {
		q.QueryType = queryType
	}
	if q.QueryType == "" {
		q.QueryType = QueryTypeSummary
	}
	q.Module = strings.TrimSpace(q.Module)
	q.Action = strings.TrimSpace(q.Action)
	if q.Module == "" && q.Action == "" {
		q.Module, q.Action = defaultReportModule, defaultReportAction
	}
	switch q.QueryType {
	case QueryTypeReport, QueryTypeEvolution, QueryTypeSummary:
		if !identifier.MatchString(q.Module) || !identifier.MatchString(q.Action) {
			return nil, badQuery("Select a report.")
		}
	case QueryTypeLive:
		if q.LastMinutes <= 0 {
			q.LastMinutes = defaultLiveMinutes
		}
		if q.LastMinutes > maxLiveMinutes {
			return nil, badQuery("Minutes must be at most %d.", maxLiveMinutes)
		}
	case QueryTypeVisits:
		if _, err := selectVisitColumns(q.Columns); err != nil {
			return nil, err
		}
		if q.Limit == 0 {
			q.Limit = defaultVisitsLimit
		}
		if q.Limit > maxVisitsLimit {
			return nil, badQuery("At most %d visits can be shown.", maxVisitsLimit)
		}
	case QueryTypeAnnotations:
	default:
		return nil, badQuery("Unknown query type %q.", q.QueryType)
	}

	if len(q.Segment) > maxSegmentLength {
		return nil, badQuery("The segment is too long.")
	}
	if len(q.Columns) > maxColumns {
		return nil, badQuery("Select at most %d columns.", maxColumns)
	}
	if len(q.Metrics) > maxMetrics {
		return nil, badQuery("Select at most %d metrics.", maxMetrics)
	}
	for _, m := range q.Metrics {
		if !metricName.MatchString(m) {
			return nil, badQuery("Invalid metric name %q.", m)
		}
	}
	if len(q.Parameters) > maxReportParams {
		return nil, badQuery("Too many report parameters.")
	}
	for k, v := range q.Parameters {
		if !reportParamKey.MatchString(k) {
			return nil, badQuery("Report parameter %q is not supported.", k)
		}
		if _, err := paramString(v); err != nil {
			return nil, badQuery("Report parameter %q: %v.", k, err)
		}
	}
	switch {
	case q.Limit < 0:
		return nil, badQuery("Limit must not be negative.")
	case q.Limit == 0 && q.QueryType == QueryTypeEvolution:
		q.Limit = defaultEvolutionRows
	case q.Limit == 0:
		q.Limit = defaultReportLimit
	case q.QueryType == QueryTypeEvolution && q.Limit > maxEvolutionRows:
		return nil, badQuery("At most %d series per dimension are supported.", maxEvolutionRows)
	case q.Limit > maxReportLimit:
		return nil, badQuery("Limit must be at most %d.", maxReportLimit)
	}
	switch q.Period {
	case "", periodAuto:
		q.Period = periodAuto
	case string(PeriodDay), string(PeriodWeek), string(PeriodMonth):
	default:
		return nil, badQuery("Period must be auto, day, week or month.")
	}
	return q, nil
}

// paramString accepts the string and number forms Matomo uses in report metadata
// (e.g. "idGoal": 1 and "idGoal": "ecommerceOrder").
func paramString(v any) (string, error) {
	var s string
	switch x := v.(type) {
	case string:
		s = x
	case float64:
		if x != float64(int64(x)) {
			return "", fmt.Errorf("not an integer")
		}
		s = strconv.FormatInt(int64(x), 10)
	default:
		return "", fmt.Errorf("unsupported value")
	}
	if !reportParamValue.MatchString(s) {
		return "", fmt.Errorf("invalid value")
	}
	return s, nil
}

// siteID resolves the query's site, falling back to the data source default.
func (q *queryModel) siteID(defaultSite int64) (int64, error) {
	s := strings.TrimSpace(q.SiteID)
	if s == "" {
		if defaultSite > 0 {
			return defaultSite, nil
		}
		return 0, badQuery("Select a site.")
	}
	if strings.HasPrefix(s, "$") {
		return 0, badQuery("The site variable %s has no value.", s)
	}
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil || id <= 0 {
		return 0, badQuery("Invalid site ID %q.", s)
	}
	return id, nil
}
