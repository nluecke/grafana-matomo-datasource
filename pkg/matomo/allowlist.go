package matomo

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// ErrNotAllowed is returned for API calls outside of the read-only allowlist.
var ErrNotAllowed = errors.New("request not allowed: the Matomo client is read-only")

// BulkMethod bundles several API calls into one HTTP request.
const BulkMethod = "API.getBulkRequest"

// readMethod matches Module.getSomething. Matomo names its read methods get*; every
// write method (add*, update*, delete*, set*, create*, invalidate*, …) fails this pattern.
var readMethod = regexp.MustCompile(`^[A-Za-z]+\.get[A-Za-z]*$`)

// bulkItemKey is the only accepted form of a bulk item parameter. PHP would also accept
// "urls", "urls[]" or "urls[0][x]"; those are rejected.
var bulkItemKey = regexp.MustCompile(`^urls\[[0-9]{1,3}\]$`)

func isBulkKey(k string) bool { return strings.HasPrefix(strings.ToLower(k), "urls") }

// reportModules may be queried with any get* method. They hold reports and metadata only.
// A view token on Matomo 5.x is not read-only (it may create annotations), and an admin
// or superuser token can change the whole instance, so this list and the method pattern
// are the plugin's read-only guarantee.
var reportModules = map[string]bool{
	// core reports
	"Actions": true, "AIAgents": true, "BotTracking": true, "Contents": true,
	"CustomDimensions": true, "CustomVariables": true, "DevicePlugins": true,
	"DevicesDetection": true, "Events": true, "Goals": true, "MultiSites": true,
	"PagePerformance": true, "Referrers": true, "Resolution": true, "Transitions": true,
	"UserCountry": true, "UserId": true, "UserLanguage": true, "VisitFrequency": true,
	"VisitTime": true, "VisitorInterest": true, "VisitsSummary": true,
	// premium plugins (Matomo Cloud / Marketplace) that publish reports via the API
	"AbTesting": true, "Cohorts": true, "CrashAnalytics": true, "CustomReports": true,
	"FormAnalytics": true, "Funnels": true, "MarketingCampaignsReporting": true,
	"MediaAnalytics": true, "MultiChannelConversionAttribution": true,
	"SearchEngineKeywordsPerformance": true, "UsersFlow": true,
}

// methods lists individually allowed methods of modules that also contain sensitive or
// expensive getters (e.g. API.getSettings, SitesManager.getAllSites for superusers,
// Live.getVisitorProfile with personal data).
var methods = map[string]bool{
	"API.get":                          true,
	"API.getMatomoVersion":             true,
	"API.getReportMetadata":            true,
	"API.getReportPagesMetadata":       true,
	"API.getMetadata":                  true,
	"API.getProcessedReport":           true,
	"API.getRowEvolution":              true,
	"API.getSegmentsMetadata":          true,
	"API.getSuggestedValuesForSegment": true,
	BulkMethod:                         true,

	"SitesManager.getSitesWithAtLeastViewAccess": true,
	"SitesManager.getSitesIdWithAdminAccess":     true,
	"SitesManager.getSiteFromId":                 true,

	"Live.getCounters":          true,
	"Live.getLastVisitsDetails": true,
	"Annotations.getAll":        true,
	"Annotations.get":           true,
	"SegmentEditor.getAll":      true,
}

// IsAllowedMethod reports whether a single (non-bulk) API method may be called.
func IsAllowedMethod(method string) bool {
	if !readMethod.MatchString(method) {
		return false
	}
	if methods[method] {
		return true
	}
	module, _, _ := strings.Cut(method, ".")
	return reportModules[module]
}

// reservedInner are parameters a bulk item must not set: they would change the
// authentication or make Matomo return something the client cannot parse.
var reservedInner = []string{"token_auth", "module", "format", "force_api_session", "urls"}

// reservedTop are set by the client itself and must not come from callers.
var reservedTop = []string{"token_auth", "module", "method", "format", "force_api_session"}

// CheckCall validates one API call, including every item of a bulk request.
// params are the call parameters without module/format/token.
func CheckCall(method string, params url.Values) error {
	if !IsAllowedMethod(method) {
		return fmt.Errorf("%w: %s", ErrNotAllowed, method)
	}
	for _, k := range reservedTop {
		if _, ok := params[k]; ok {
			return fmt.Errorf("%w: parameter %q is set by the client", ErrNotAllowed, k)
		}
	}
	if method != BulkMethod {
		for k := range params {
			if isBulkKey(k) {
				return fmt.Errorf("%w: urls[] outside of %s", ErrNotAllowed, BulkMethod)
			}
		}
		return nil
	}
	n := 0
	for k, vs := range params {
		if !isBulkKey(k) {
			continue
		}
		if !bulkItemKey.MatchString(k) || len(vs) != 1 {
			return fmt.Errorf("%w: malformed bulk parameter %q", ErrNotAllowed, k)
		}
		for _, v := range vs {
			n++
			if err := checkBulkItem(v); err != nil {
				return fmt.Errorf("%s %s: %w", BulkMethod, k, err)
			}
		}
	}
	if n == 0 {
		return fmt.Errorf("%w: empty %s", ErrNotAllowed, BulkMethod)
	}
	return nil
}

func checkBulkItem(raw string) error {
	q, err := url.ParseQuery(raw)
	if err != nil {
		return fmt.Errorf("%w: unparsable bulk item", ErrNotAllowed)
	}
	for _, k := range reservedInner {
		if _, ok := q[k]; ok {
			return fmt.Errorf("%w: parameter %q in bulk item", ErrNotAllowed, k)
		}
	}
	for k := range q {
		if isBulkKey(k) {
			return fmt.Errorf("%w: nested bulk request", ErrNotAllowed)
		}
	}
	ms := q["method"]
	if len(ms) != 1 {
		return fmt.Errorf("%w: bulk item needs exactly one method", ErrNotAllowed)
	}
	if ms[0] == BulkMethod {
		return fmt.Errorf("%w: nested bulk request", ErrNotAllowed)
	}
	if !IsAllowedMethod(ms[0]) {
		return fmt.Errorf("%w: %s", ErrNotAllowed, ms[0])
	}
	return nil
}
