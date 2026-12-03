package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

var _ backend.CallResourceHandler = (*Datasource)(nil)

const (
	metadataTTL      = time.Hour
	segmentValuesTTL = 10 * time.Minute
	maxSegmentValues = 1000
)

var segmentName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.]{0,127}$`)

// CallResource serves lookups for the query editor and template variables:
//
//	GET sites                              sites with view access
//	GET reports?siteId=N                   report metadata (category, report, metrics)
//	GET segments?siteId=N                  saved segments and segment dimensions
//	GET segment-values?siteId=N&segment=S  suggested values of a segment dimension
//	GET matomo-url                         Matomo root URL of this data source (for dashboard links)
func (d *Datasource) CallResource(ctx context.Context, req *backend.CallResourceRequest, sender backend.CallResourceResponseSender) error {
	if req.Method != http.MethodGet {
		return sendJSON(sender, http.StatusMethodNotAllowed, errorBody("Method not allowed."))
	}
	if d.settingsErr != nil {
		return sendJSON(sender, http.StatusBadRequest, errorBody(sentence(d.settingsErr.Error())))
	}
	u, err := url.Parse(req.URL)
	if err != nil {
		return sendJSON(sender, http.StatusBadRequest, errorBody("Invalid request."))
	}
	query := u.Query()

	var out any
	switch req.Path {
	case "sites":
		out, err = d.resourceSites(ctx)
	case "matomo-url":
		// The normalized root URL; settings never accept credentials in the URL.
		out = map[string]string{"url": d.settings.RootURL}
	case "reports":
		out, err = d.withSite(ctx, query, d.resourceReports)
	case "segments":
		out, err = d.withSite(ctx, query, d.resourceSegments)
	case "segment-values":
		out, err = d.withSite(ctx, query, func(ctx context.Context, site int64) (any, error) {
			return d.resourceSegmentValues(ctx, site, query.Get("segment"))
		})
	default:
		return sendJSON(sender, http.StatusNotFound, errorBody("Not found."))
	}
	if err != nil {
		var qe *queryError
		if errors.As(err, &qe) {
			return sendJSON(sender, http.StatusBadRequest, errorBody(qe.msg))
		}
		backend.Logger.FromContext(ctx).Warn("Resource request failed", "path", req.Path, "error", err)
		return sendJSON(sender, http.StatusBadGateway, errorBody(describeQueryError(err, d.settings.TimeoutSeconds)))
	}
	return sendJSON(sender, http.StatusOK, out)
}

func (d *Datasource) withSite(ctx context.Context, q url.Values, fn func(context.Context, int64) (any, error)) (any, error) {
	qm := &queryModel{SiteID: q.Get("siteId")}
	id, err := qm.siteID(d.settings.DefaultSiteID)
	if err != nil {
		return nil, err
	}
	if _, err := d.site(ctx, id); err != nil {
		return nil, err
	}
	return fn(ctx, id)
}

type siteOption struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Timezone string `json:"timezone"`
	Currency string `json:"currency"`
}

func (d *Datasource) resourceSites(ctx context.Context) (any, error) {
	ttl := sitesTTL
	if d.cacheTTL() == 0 {
		ttl = 0
	}
	body, err := d.call(ctx, "SitesManager.getSitesWithAtLeastViewAccess", url.Values{}, ttl)
	if err != nil {
		return nil, err
	}
	var sites []struct {
		ID       json.Number `json:"idsite"`
		Name     string      `json:"name"`
		Timezone string      `json:"timezone"`
		Currency string      `json:"currency"`
	}
	if err := json.Unmarshal(body, &sites); err != nil {
		return nil, err
	}
	out := make([]siteOption, 0, len(sites))
	for _, s := range sites {
		id, err := strconv.ParseInt(s.ID.String(), 10, 64)
		if err != nil {
			continue
		}
		out = append(out, siteOption{ID: id, Name: s.Name, Timezone: s.Timezone, Currency: s.Currency})
	}
	return out, nil
}

type metricOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type,omitempty"`
	// Description from metricsDocumentation, if any.
	Description string `json:"description,omitempty"`
}

type reportOption struct {
	ID          string         `json:"id"`
	Category    string         `json:"category"`
	Subcategory string         `json:"subcategory,omitempty"`
	Name        string         `json:"name"`
	Module      string         `json:"module"`
	Action      string         `json:"action"`
	Parameters  map[string]any `json:"parameters,omitempty"`
	Dimension   string         `json:"dimension,omitempty"`
	Metrics     []metricOption `json:"metrics"`
}

// resourceReports condenses API.getReportMetadata (≈ 180 KB) to what the editor needs.
func (d *Datasource) resourceReports(ctx context.Context, site int64) (any, error) {
	p := url.Values{}
	p.Set("idSite", strconv.FormatInt(site, 10))
	p.Set("period", "day")
	p.Set("date", "yesterday")
	body, err := d.call(ctx, "API.getReportMetadata", p, d.metaTTL(metadataTTL))
	if err != nil {
		return nil, err
	}
	var raw []struct {
		Category      string         `json:"category"`
		Subcategory   string         `json:"subcategory"`
		Name          string         `json:"name"`
		Module        string         `json:"module"`
		Action        string         `json:"action"`
		Parameters    map[string]any `json:"parameters"`
		Dimension     string         `json:"dimension"`
		UniqueID      string         `json:"uniqueId"`
		Metrics       jsonObject     `json:"metrics"`
		Processed     jsonObject     `json:"processedMetrics"`
		MetricTypes   map[string]any `json:"metricTypes"`
		Documentation map[string]any `json:"metricsDocumentation"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	out := make([]reportOption, 0, len(raw))
	for _, r := range raw {
		if !identifier.MatchString(r.Module) || !identifier.MatchString(r.Action) {
			continue
		}
		ro := reportOption{
			ID: r.UniqueID, Category: r.Category, Subcategory: r.Subcategory, Name: r.Name,
			Module: r.Module, Action: r.Action, Parameters: r.Parameters, Dimension: r.Dimension,
		}
		seen := map[string]bool{}
		for _, obj := range []jsonObject{r.Metrics, r.Processed} {
			for _, k := range obj.keys {
				if seen[k] {
					continue
				}
				seen[k] = true
				var name string
				_ = json.Unmarshal(obj.values[k], &name)
				m := metricOption{ID: k, Name: name}
				if t, ok := r.MetricTypes[k].(string); ok {
					m.Type = t
				}
				if doc, ok := r.Documentation[k].(string); ok {
					m.Description = doc
				}
				ro.Metrics = append(ro.Metrics, m)
			}
		}
		out = append(out, ro)
	}
	return out, nil
}

type segmentOption struct {
	Segment  string `json:"segment"`
	Name     string `json:"name"`
	Category string `json:"category,omitempty"`
	Type     string `json:"type,omitempty"`
}

type segmentsResponse struct {
	// Saved segments (definition = value for the query's segment field).
	Saved []segmentOption `json:"saved"`
	// Dimensions usable in segment definitions and for segment-value variables.
	Dimensions []segmentOption `json:"dimensions"`
}

func (d *Datasource) resourceSegments(ctx context.Context, site int64) (any, error) {
	p := url.Values{}
	p.Set("idSite", strconv.FormatInt(site, 10))
	body, err := d.call(ctx, "SegmentEditor.getAll", p, d.metaTTL(segmentValuesTTL))
	if err != nil {
		return nil, err
	}
	var saved []struct {
		Definition string `json:"definition"`
		Name       string `json:"name"`
	}
	if err := json.Unmarshal(body, &saved); err != nil {
		return nil, err
	}

	pm := url.Values{}
	pm.Set("idSites", strconv.FormatInt(site, 10))
	body, err = d.call(ctx, "API.getSegmentsMetadata", pm, d.metaTTL(metadataTTL))
	if err != nil {
		return nil, err
	}
	var dims []segmentOption
	if err := json.Unmarshal(body, &dims); err != nil {
		return nil, err
	}
	out := segmentsResponse{Saved: make([]segmentOption, 0, len(saved)), Dimensions: dims}
	for _, s := range saved {
		out.Saved = append(out.Saved, segmentOption{Segment: s.Definition, Name: s.Name})
	}
	if out.Dimensions == nil {
		out.Dimensions = []segmentOption{}
	}
	return out, nil
}

func (d *Datasource) resourceSegmentValues(ctx context.Context, site int64, segment string) ([]string, error) {
	if !segmentName.MatchString(segment) {
		return nil, badQuery("Select a segment dimension.")
	}
	p := url.Values{}
	p.Set("idSite", strconv.FormatInt(site, 10))
	p.Set("segmentName", segment)
	body, err := d.call(ctx, "API.getSuggestedValuesForSegment", p, d.metaTTL(segmentValuesTTL))
	if err != nil {
		return nil, err
	}
	var raw []json.RawMessage
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, err
	}
	out := make([]string, 0, min(len(raw), maxSegmentValues))
	for _, r := range raw {
		if len(out) == maxSegmentValues {
			break
		}
		var s string
		if json.Unmarshal(r, &s) == nil {
			out = append(out, s)
		} else if v, ok := number(r); ok {
			out = append(out, strconv.FormatFloat(v, 'f', -1, 64))
		}
	}
	return out, nil
}

// metaTTL caches metadata unless caching is disabled.
func (d *Datasource) metaTTL(t time.Duration) time.Duration {
	if d.cacheTTL() == 0 {
		return 0
	}
	return t
}

func errorBody(msg string) map[string]string { return map[string]string{"error": msg} }

func sendJSON(sender backend.CallResourceResponseSender, status int, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return sender.Send(&backend.CallResourceResponse{
		Status:  status,
		Headers: map[string][]string{"Content-Type": {"application/json"}},
		Body:    b,
	})
}
