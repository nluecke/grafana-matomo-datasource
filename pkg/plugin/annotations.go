package plugin

import (
	"encoding/json"
	"fmt"
	"html"
	"sort"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/data"
)

// matomoAnnotation is one entry of Annotations.getAll. Matomo stores annotations per day
// in the site's time zone.
type matomoAnnotation struct {
	Date    string      `json:"date"`
	Note    string      `json:"note"`
	Starred json.Number `json:"starred"`
}

func (d *Datasource) planAnnotations(rc reportCall) *plan {
	p := rc.params(PeriodRange, rc.r.Param())
	return &plan{method: "Annotations.getAll", params: p, ttl: d.ttl(rc.r, rc.loc), bulk: true,
		build: func(body []byte) (data.Frames, error) {
			notes, err := parseAnnotations(body)
			if err != nil {
				return nil, err
			}
			return data.Frames{annotationsFrame(notes, rc.loc, rc.q.StarredOnly)}, nil
		}}
}

// parseAnnotations accepts the list form Matomo returns ([[…]] for one site) and an object
// keyed by site id.
func parseAnnotations(body []byte) ([]matomoAnnotation, error) {
	var perSite [][]matomoAnnotation
	switch jsonKind(body) {
	case '[':
		if err := json.Unmarshal(body, &perSite); err != nil {
			return nil, fmt.Errorf("decode annotations: %w", err)
		}
	case '{':
		var m map[string][]matomoAnnotation
		if err := json.Unmarshal(body, &m); err != nil {
			return nil, fmt.Errorf("decode annotations: %w", err)
		}
		for _, v := range m {
			perSite = append(perSite, v)
		}
	default:
		return nil, fmt.Errorf("unexpected Annotations.getAll response")
	}
	var out []matomoAnnotation
	for _, s := range perSite {
		out = append(out, s...)
	}
	return out, nil
}

func annotationsFrame(notes []matomoAnnotation, loc *time.Location, starredOnly bool) *data.Frame {
	type row struct {
		t          time.Time
		text, tags string
	}
	var rows []row
	for _, n := range notes {
		starred := n.Starred.String() == "1"
		if starredOnly && !starred {
			continue
		}
		t, err := PeriodStart(n.Date, loc)
		if err != nil {
			continue
		}
		tags := []string{"Matomo"}
		if starred {
			tags = append(tags, "starred")
		}
		// Matomo may return the note HTML-escaped (sanitizeInputValue).
		rows = append(rows, row{t: t, text: html.UnescapeString(n.Note), tags: strings.Join(tags, ",")})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].t.Before(rows[j].t) })

	times := make([]time.Time, len(rows))
	texts := make([]string, len(rows))
	tags := make([]string, len(rows))
	for i, r := range rows {
		times[i], texts[i], tags[i] = r.t, r.text, r.tags
	}
	// Field names follow Grafana's annotation event fields (time, text, tags split on ",").
	// Matomo's ids and user logins are left out: Grafana reads "id" and "login" as its own
	// annotation ids and users.
	return data.NewFrame("Annotations.getAll",
		data.NewField("time", nil, times),
		data.NewField("text", nil, texts),
		data.NewField("tags", nil, tags),
	)
}
