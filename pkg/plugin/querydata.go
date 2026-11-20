package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/data"
	"github.com/nluecke/grafana-matomo-datasource/pkg/matomo"
)

const (
	// closedPeriodTTL caches results for periods that ended before today. Matomo only
	// changes them when archives are invalidated (log import, late tracking requests).
	closedPeriodTTL = 6 * time.Hour
	// sitesTTL caches the site list (time zones, currencies).
	sitesTTL = 10 * time.Minute
	// liveTTL is the minimum cache time for real-time counters; Matomo Cloud limits raw
	// data queries to 8 concurrent requests per account.
	liveTTL = 30 * time.Second
	// maxParallelQueries bounds concurrent queries of one request.
	maxParallelQueries = 4
)

// QueryData runs the queries of one request concurrently.
func (d *Datasource) QueryData(ctx context.Context, req *backend.QueryDataRequest) (*backend.QueryDataResponse, error) {
	response := backend.NewQueryDataResponse()
	if d.settingsErr != nil {
		for _, q := range req.Queries {
			response.Responses[q.RefID] = backend.ErrDataResponse(backend.StatusBadRequest, sentence(d.settingsErr.Error()))
		}
		return response, nil
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, maxParallelQueries)
	for _, q := range req.Queries {
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			res := d.query(ctx, q)
			mu.Lock()
			response.Responses[q.RefID] = res
			mu.Unlock()
		})
	}
	wg.Wait()
	return response, nil
}

func (d *Datasource) query(ctx context.Context, dq backend.DataQuery) backend.DataResponse {
	q, err := parseQuery(dq.JSON, dq.QueryType)
	if err != nil {
		return d.errorResponse(ctx, err, dq.RefID, 0)
	}
	siteID, err := q.siteID(d.settings.DefaultSiteID)
	if err != nil {
		return d.errorResponse(ctx, err, dq.RefID, 0)
	}
	site, err := d.site(ctx, siteID)
	if err != nil {
		return d.errorResponse(ctx, err, dq.RefID, siteID)
	}
	loc, err := LoadSiteLocation(site.Timezone)
	if err != nil {
		return d.errorResponse(ctx, badQuery("Site %d has an unsupported time zone %q.", siteID, site.Timezone), dq.RefID, siteID)
	}

	var frames data.Frames
	switch q.QueryType {
	case QueryTypeLive:
		frames, err = d.queryLive(ctx, q, siteID)
	default:
		r, ok := SiteDateRange(dq.TimeRange.From, dq.TimeRange.To, d.now(), loc)
		if !ok {
			f := data.NewFrame(dq.RefID)
			f.AppendNotices(data.Notice{Severity: data.NoticeSeverityInfo, Text: "The time range lies in the future; Matomo has no data for it."})
			return backend.DataResponse{Frames: data.Frames{f}}
		}
		rc := reportCall{q: q, siteID: siteID, site: site, loc: loc, r: r}
		switch q.QueryType {
		case QueryTypeSummary:
			frames, err = d.querySummary(ctx, rc)
		case QueryTypeReport:
			frames, err = d.queryReport(ctx, rc)
		case QueryTypeEvolution:
			frames, err = d.queryEvolution(ctx, rc, dq.Interval, dq.MaxDataPoints)
		}
	}
	if err != nil {
		return d.errorResponse(ctx, err, dq.RefID, siteID)
	}
	for _, f := range frames {
		f.RefID = dq.RefID
	}
	return backend.DataResponse{Frames: frames}
}

// reportCall carries the resolved context of a report query.
type reportCall struct {
	q      *queryModel
	siteID int64
	site   matomo.Site
	loc    *time.Location
	r      DateRange
}

func (rc reportCall) method() string { return rc.q.Module + "." + rc.q.Action }

func (rc reportCall) params(period Period, date string) url.Values {
	p := url.Values{}
	p.Set("idSite", strconv.FormatInt(rc.siteID, 10))
	p.Set("period", string(period))
	p.Set("date", date)
	if s := strings.TrimSpace(rc.q.Segment); s != "" {
		p.Set("segment", s)
	}
	keys := make([]string, 0, len(rc.q.Parameters))
	for k := range rc.q.Parameters {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v, _ := paramString(rc.q.Parameters[k]) // validated in parseQuery
		p.Set(k, v)
	}
	return p
}

func (d *Datasource) querySummary(ctx context.Context, rc reportCall) (data.Frames, error) {
	period, date := SummaryPeriod(rc.r)
	body, err := d.call(ctx, rc.method(), rc.params(period, date), d.ttl(rc.r, rc.loc))
	if err != nil {
		return nil, err
	}
	if jsonKind(body) != '{' {
		return nil, badQuery("The report %s has a dimension; use the query type \"Report\" for it.", rc.method())
	}
	var obj jsonObject
	if err := json.Unmarshal(body, &obj); err != nil {
		return nil, fmt.Errorf("decode summary: %w", err)
	}
	metrics := metricColumns(rc.q.Metrics, &obj)
	var notices []data.Notice
	metrics, notices = dropUniques(metrics, period, notices)
	f := summaryFrame(rc.method(), &obj, metrics, rc.site.Currency)
	notices = append(notices, missingNotice(missingMetrics(metrics, &obj))...)
	notices = append(notices, segmentNotice(rc.q.Segment, allZero(metrics, &obj))...)
	f.AppendNotices(notices...)
	return data.Frames{f}, nil
}

func (d *Datasource) queryReport(ctx context.Context, rc reportCall) (data.Frames, error) {
	period, date := SummaryPeriod(rc.r)
	p := rc.params(period, date)
	p.Set("filter_limit", strconv.Itoa(rc.q.Limit))
	if rc.q.Flat {
		p.Set("flat", "1")
	}
	if len(rc.q.Metrics) > 0 {
		p.Set("filter_sort_column", rc.q.Metrics[0])
		p.Set("filter_sort_order", "desc")
	}
	body, err := d.call(ctx, rc.method(), p, d.ttl(rc.r, rc.loc))
	if err != nil {
		return nil, err
	}
	var notices []data.Notice
	switch jsonKind(body) {
	case '{':
		// Report without dimension: one row.
		var obj jsonObject
		if err := json.Unmarshal(body, &obj); err != nil {
			return nil, fmt.Errorf("decode report: %w", err)
		}
		metrics := metricColumns(rc.q.Metrics, &obj)
		metrics, notices = dropUniques(metrics, period, notices)
		f := summaryFrame(rc.method(), &obj, metrics, rc.site.Currency)
		f.AppendNotices(append(notices, missingNotice(missingMetrics(metrics, &obj))...)...)
		return data.Frames{f}, nil
	case '[':
		var rows []*jsonObject
		if err := json.Unmarshal(body, &rows); err != nil {
			return nil, fmt.Errorf("decode report rows: %w", err)
		}
		metrics := metricColumns(rc.q.Metrics, rows...)
		metrics, notices = dropUniques(metrics, period, notices)
		f := reportFrame(rc.method(), rows, metrics, rc.site.Currency)
		if len(rows) > 0 {
			notices = append(notices, missingNotice(missingMetrics(metrics, rows...))...)
		} else {
			notices = append(notices, noDataNotice())
		}
		notices = append(notices, segmentNotice(rc.q.Segment, allZero(metrics, rows...))...)
		f.AppendNotices(notices...)
		return data.Frames{f}, nil
	}
	return nil, fmt.Errorf("unexpected report response")
}

func (d *Datasource) queryEvolution(ctx context.Context, rc reportCall, interval time.Duration, maxPoints int64) (data.Frames, error) {
	period := Period(rc.q.Period)
	var fine bool
	if rc.q.Period == periodAuto {
		period, fine = EvolutionPeriod(rc.r, interval, maxPoints)
	}
	p := rc.params(period, rc.r.Param())
	p.Set("filter_limit", strconv.Itoa(rc.q.Limit))
	if rc.q.Flat {
		p.Set("flat", "1")
	}
	body, err := d.call(ctx, rc.method(), p, d.ttl(rc.r, rc.loc))
	if err != nil {
		return nil, err
	}
	points, err := parseEvolution(body, rc.loc)
	if err != nil {
		return nil, err
	}

	var objs []*jsonObject
	hasRows := false
	for _, pt := range points {
		if pt.obj != nil {
			objs = append(objs, pt.obj)
		}
		if pt.rows != nil {
			hasRows = true
			objs = append(objs, pt.rows...)
		}
	}
	metrics := metricColumns(rc.q.Metrics, objs...)

	var notices []data.Notice
	if fine {
		notices = append(notices, data.Notice{Severity: data.NoticeSeverityInfo,
			Text: "Matomo reports by day at the finest; the panel interval is shorter than a day."})
	}
	if len(objs) == 0 {
		notices = append(notices, noDataNotice())
	} else {
		notices = append(notices, missingNotice(missingMetrics(metrics, objs...))...)
	}
	notices = append(notices, segmentNotice(rc.q.Segment, allZero(metrics, objs...))...)

	var frames data.Frames
	if hasRows {
		frames = evolutionRowFrames(rc.method(), points, metrics, rc.q.Limit, rc.site.Currency)
		if len(frames) == 0 {
			frames = data.Frames{data.NewFrame(rc.method())}
		}
	} else {
		frames = data.Frames{evolutionFrame(rc.method(), points, metrics, rc.site.Currency)}
	}
	frames[0].AppendNotices(notices...)
	return frames, nil
}

func (d *Datasource) queryLive(ctx context.Context, q *queryModel, siteID int64) (data.Frames, error) {
	p := url.Values{}
	p.Set("idSite", strconv.FormatInt(siteID, 10))
	p.Set("lastMinutes", strconv.Itoa(q.LastMinutes))
	if s := strings.TrimSpace(q.Segment); s != "" {
		p.Set("segment", s)
	}
	ttl := liveTTL
	if d.cacheTTL() == 0 {
		ttl = 0
	}
	body, err := d.call(ctx, "Live.getCounters", p, ttl)
	if err != nil {
		return nil, err
	}
	var rows []*jsonObject
	if err := json.Unmarshal(body, &rows); err != nil || len(rows) == 0 {
		return nil, fmt.Errorf("unexpected Live.getCounters response")
	}
	metrics := metricColumns(q.Metrics, rows[0])
	f := summaryFrame("Live.getCounters", rows[0], metrics, "")
	f.AppendNotices(missingNotice(missingMetrics(metrics, rows[0]))...)
	return data.Frames{f}, nil
}

// dropUniques removes unique visitor/user counts for periods Matomo does not compute them
// for (range, year) instead of showing a misleading 0.
func dropUniques(metrics []string, period Period, notices []data.Notice) ([]string, []data.Notice) {
	if UniquesAvailable(period) {
		return metrics, notices
	}
	kept := metrics[:0:0]
	var dropped []string
	for _, m := range metrics {
		if isUniqueMetric(m) {
			dropped = append(dropped, m)
			continue
		}
		kept = append(kept, m)
	}
	if len(dropped) > 0 {
		notices = append(notices, data.Notice{Severity: data.NoticeSeverityInfo, Text: fmt.Sprintf(
			"%s omitted: Matomo computes unique counts only for a single day, calendar week or calendar month "+
				"(the time range is %s). Unique counts of shorter periods cannot be added up.",
			strings.Join(dropped, ", "), period)})
	}
	return kept, notices
}

func missingNotice(missing []string) []data.Notice {
	if len(missing) == 0 {
		return nil
	}
	return []data.Notice{{Severity: data.NoticeSeverityWarning,
		Text: "Not in the report: " + strings.Join(missing, ", ") + "."}}
}

// allZero reports whether no object has a non-zero value for any metric.
func allZero(metrics []string, objs ...*jsonObject) bool {
	for _, o := range objs {
		for _, m := range metrics {
			if v, ok := number(o.values[m]); ok && v != 0 {
				return false
			}
		}
	}
	return true
}

// segmentNotice explains an empty result with a segment: Matomo instances that do not
// archive on request (Matomo Cloud, browser archiving disabled) return zeros, not an error,
// for segments that are not pre-processed.
func segmentNotice(segment string, empty bool) []data.Notice {
	if strings.TrimSpace(segment) == "" || !empty {
		return nil
	}
	return []data.Notice{{Severity: data.NoticeSeverityInfo, Text: "No data for this segment. " +
		"If Matomo does not archive reports on request (Matomo Cloud, browser archiving disabled), only segments " +
		"saved in Matomo's segment editor as pre-processed return data, after the next archiving run."}}
}

func noDataNotice() data.Notice {
	return data.Notice{Severity: data.NoticeSeverityInfo, Text: "No data for this time range. " +
		"Matomo shows data once the reports are archived; on Matomo Cloud and with browser archiving " +
		"disabled this happens periodically."}
}

// cacheTTL is the configured TTL for periods that include today.
func (d *Datasource) cacheTTL() time.Duration {
	if d.settings.CacheTTLSeconds == nil {
		return 0
	}
	return time.Duration(*d.settings.CacheTTLSeconds) * time.Second
}

// ttl returns the cache time for a range: the configured TTL when it includes today
// (Matomo still updates it), otherwise a long TTL for closed periods. 0 disables caching.
func (d *Datasource) ttl(r DateRange, loc *time.Location) time.Duration {
	t := d.cacheTTL()
	if t <= 0 {
		return 0
	}
	if r.IncludesToday(d.now(), loc) {
		return t
	}
	return max(t, closedPeriodTTL)
}

// call runs one API method through the cache.
func (d *Datasource) call(ctx context.Context, method string, params url.Values, ttl time.Duration) ([]byte, error) {
	body, _, err := d.cache.Do(ctx, matomo.CacheKey(method, params), ttl, func(ctx context.Context) ([]byte, error) {
		return d.client.CallRaw(ctx, method, params)
	})
	return body, err
}

// site looks up a site the token can see (cached site list).
func (d *Datasource) site(ctx context.Context, id int64) (matomo.Site, error) {
	ttl := sitesTTL
	if d.cacheTTL() == 0 {
		ttl = 0
	}
	body, err := d.call(ctx, "SitesManager.getSitesWithAtLeastViewAccess", url.Values{}, ttl)
	if err != nil {
		return matomo.Site{}, err
	}
	var sites []matomo.Site
	if err := json.Unmarshal(body, &sites); err != nil {
		return matomo.Site{}, fmt.Errorf("decode sites: %w", err)
	}
	for _, s := range sites {
		if int64(s.ID) == id {
			return s, nil
		}
	}
	return matomo.Site{}, badQuery("Site %d does not exist or the token has no view access to it.", id)
}

// errorResponse logs the full error and returns a fixed, user-facing message.
func (d *Datasource) errorResponse(ctx context.Context, err error, refID string, siteID int64) backend.DataResponse {
	var qe *queryError
	if errors.As(err, &qe) {
		return backend.ErrDataResponse(backend.StatusBadRequest, qe.msg)
	}
	backend.Logger.FromContext(ctx).Warn("Query failed", "refId", refID, "site", siteID, "error", err)
	return backend.ErrDataResponse(statusFor(err), describeQueryError(err, d.settings.TimeoutSeconds))
}

func statusFor(err error) backend.Status {
	var apiErr *matomo.APIError
	if errors.As(err, &apiErr) {
		switch {
		case apiErr.StatusCode == http.StatusUnauthorized:
			return backend.StatusUnauthorized
		case apiErr.StatusCode == http.StatusTooManyRequests:
			return backend.StatusTooManyRequests
		case apiErr.StatusCode < 300 || apiErr.StatusCode == http.StatusBadRequest || apiErr.StatusCode == http.StatusNotFound:
			return backend.StatusBadRequest
		}
		return backend.StatusBadGateway
	}
	if errors.Is(err, context.DeadlineExceeded) || isTimeout(err) {
		return backend.StatusTimeout
	}
	return backend.StatusInternal
}

func describeQueryError(err error, timeoutSeconds int) string {
	var apiErr *matomo.APIError
	if errors.As(err, &apiErr) {
		switch {
		case apiErr.StatusCode == http.StatusUnauthorized:
			return "Matomo denied access (401): the token is invalid or has no view access to this site."
		case apiErr.StatusCode == http.StatusNotFound:
			return "The report is not available in this Matomo (404): the plugin providing it may be disabled."
		case apiErr.StatusCode < 300 || apiErr.StatusCode == http.StatusBadRequest:
			// Validation errors (invalid segment, unknown method, wrong parameter) are
			// useful to the user; Matomo errors that leak internals are not shown.
			if msg := safeMatomoMessage(apiErr.Message); msg != "" {
				return "Matomo: " + msg
			}
			return "Matomo rejected the query. See the Grafana server log for details."
		}
	}
	if errors.Is(err, context.DeadlineExceeded) || isTimeout(err) {
		return fmt.Sprintf("Matomo did not answer within %d s. It may be archiving this report on request "+
			"(large sites, a new segment or a custom range); run core:archive regularly, mark segments as "+
			"pre-processed, or raise the timeout in the data source settings.", timeoutSeconds)
	}
	return describeHealthError(err, false)
}

func isTimeout(err error) bool {
	var t interface{ Timeout() bool }
	return errors.As(err, &t) && t.Timeout()
}

// safeMatomoMessage returns Matomo's validation message if it does not look like an
// internal error (SQL, stack traces, file paths) and is short.
func safeMatomoMessage(msg string) string {
	msg = strings.TrimSpace(msg)
	if msg == "" || len(msg) > 300 {
		return ""
	}
	lower := strings.ToLower(msg)
	for _, bad := range []string{"sqlstate", "mysql", "mariadb", "stack trace", ".php", "exception", "/var/", "token"} {
		if strings.Contains(lower, bad) {
			return ""
		}
	}
	return msg
}
