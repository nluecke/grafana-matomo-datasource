package plugin

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/nluecke/grafana-matomo-datasource/pkg/matomo"
)

const (
	healthTimeout = 20 * time.Second
	// minTestedMajor is the oldest Matomo major version the plugin is tested against.
	minTestedMajor = 5
)

// CheckHealth verifies URL, token and site access without any cache:
//  1. API.getMatomoVersion – reachable, really Matomo, token accepted
//  2. SitesManager.getSitesWithAtLeastViewAccess – at least one site visible (and the
//     default site, if configured)
//  3. SitesManager.getSitesIdWithAdminAccess – warn when the token has more rights than needed
func (d *Datasource) CheckHealth(ctx context.Context, _ *backend.CheckHealthRequest) (*backend.CheckHealthResult, error) {
	if d.settingsErr != nil {
		return healthError(sentence(d.settingsErr.Error())), nil
	}
	ctx, cancel := context.WithTimeout(ctx, healthTimeout)
	defer cancel()
	logger := backend.Logger.FromContext(ctx)

	version, err := d.client.Version(ctx)
	if err != nil {
		// Details stay in the server log; the UI message is fixed per failure type so it
		// does not reveal hostnames, addresses, transport details or Matomo internals.
		logger.Warn("Health check failed", "step", "version", "error", err)
		return healthError(describeHealthError(err, d.settings.EnableSecureSocksProxy)), nil
	}

	sites, err := d.client.Sites(ctx)
	if err != nil {
		logger.Warn("Health check failed", "step", "sites", "error", err)
		return healthError(describeHealthError(err, d.settings.EnableSecureSocksProxy)), nil
	}
	if len(sites) == 0 {
		return healthError("Connected to Matomo, but the token has no view access to any site. " +
			"Give the token's user at least view access to the sites you want to use."), nil
	}
	if id := d.settings.DefaultSiteID; id > 0 && !hasSite(sites, id) {
		return healthError(fmt.Sprintf("Connected to Matomo, but the default site ID %d does not exist "+
			"or the token has no view access to it.", id)), nil
	}

	msg := fmt.Sprintf("Connected to Matomo %s. %s visible.", version, plural(len(sites), "site", "sites"))
	if major := matomo.MajorVersion(version); major > 0 && major < minTestedMajor {
		msg += fmt.Sprintf(" Matomo %d is not tested with this plugin; Matomo 5 or later is recommended.", major)
	}

	// Best effort: a failure here must not fail the health check.
	if admin, err := d.client.AdminSiteIDs(ctx); err != nil {
		logger.Debug("Health check: admin access lookup failed", "error", err)
	} else if len(admin) > 0 {
		msg += " " + adminHint(len(admin), matomo.MajorVersion(version))
	}
	return &backend.CheckHealthResult{Status: backend.HealthStatusOk, Message: msg}, nil
}

func adminHint(n, major int) string {
	hint := fmt.Sprintf("Note: the token has admin rights on %s. The plugin only reads; ", plural(n, "site", "sites"))
	if major >= 6 {
		return hint + "a token with access level \"view\" is enough."
	}
	return hint + "a token of a user with view access only is enough."
}

func hasSite(sites []matomo.Site, id int64) bool {
	for _, s := range sites {
		if int64(s.ID) == id {
			return true
		}
	}
	return false
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// sentence capitalizes the first letter of a Go error string for display.
func sentence(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func healthError(msg string) *backend.CheckHealthResult {
	return &backend.CheckHealthResult{Status: backend.HealthStatusError, Message: msg}
}

const urlHint = "The URL must be the Matomo root, e.g. https://<name>.matomo.cloud/ or https://<host>/<path-to-matomo>/."

func describeHealthError(err error, viaPDC bool) string {
	var apiErr *matomo.APIError
	if errors.As(err, &apiErr) {
		// The client always sends language=en, so the message prefix is stable.
		switch {
		case apiErr.StatusCode == http.StatusUnauthorized && strings.Contains(apiErr.Message, "at least one website"):
			return "Matomo accepted the token, but its user has no view access to any site."
		case apiErr.StatusCode == http.StatusUnauthorized:
			return "Matomo rejected the token (401). Check that the token is valid and not expired."
		case apiErr.StatusCode == http.StatusForbidden:
			return "Matomo denied access (403). A proxy or firewall in front of Matomo may block API requests."
		case apiErr.StatusCode == http.StatusTooManyRequests:
			return "Matomo is rate limiting requests (429). Try again later."
		case apiErr.StatusCode == http.StatusNotFound:
			return "Matomo API not found (404). " + urlHint
		case apiErr.StatusCode >= 500:
			return fmt.Sprintf("Matomo reported a server error (HTTP %d). Check the Matomo server logs.", apiErr.StatusCode)
		}
		return fmt.Sprintf("Matomo returned an unexpected error (HTTP %d). See the Grafana server log for details.", apiErr.StatusCode)
	}

	var unexpected *matomo.UnexpectedResponseError
	if errors.As(err, &unexpected) {
		switch {
		case unexpected.Installer:
			return "Matomo at this URL is not installed yet. Finish the Matomo installation first."
		case unexpected.StatusCode == http.StatusNotFound:
			return "No Matomo found at this URL (404). " + urlHint
		case unexpected.StatusCode == http.StatusUnauthorized || unexpected.StatusCode == http.StatusForbidden:
			return fmt.Sprintf("The URL asks for a login (HTTP %d) instead of answering like the Matomo API. "+
				"A proxy with authentication in front of Matomo is not supported.", unexpected.StatusCode)
		}
		return "The URL did not answer like the Matomo API (no JSON). " + urlHint
	}

	if errors.Is(err, matomo.ErrNotAllowed) {
		return "The request was blocked because the Matomo client only sends read requests."
	}
	if errors.Is(err, matomo.ErrResponseTooLarge) {
		return "Matomo sent an unexpectedly large response. See the Grafana server log for details."
	}

	var unknownAuth x509.UnknownAuthorityError
	var certInvalid x509.CertificateInvalidError
	var hostErr x509.HostnameError
	if errors.As(err, &unknownAuth) || errors.As(err, &certInvalid) || errors.As(err, &hostErr) ||
		strings.Contains(err.Error(), "x509:") || strings.Contains(err.Error(), "tls:") {
		return "TLS error while connecting to Matomo: the server certificate could not be verified. " +
			"For an internal CA enable \"With CA cert\" in the TLS settings and paste the CA certificate."
	}

	if errors.Is(err, context.DeadlineExceeded) {
		return "Timed out connecting to Matomo. Check the URL and that Grafana can reach the host."
	}

	var netErr net.Error
	var urlErr *url.Error
	if viaPDC && (errors.As(err, &netErr) || errors.As(err, &urlErr)) {
		return "Cannot reach Matomo through Private Data Source Connect. " +
			"Check that the PDC agent is running and can reach the Matomo URL from its network."
	}
	if errors.As(err, &netErr) || errors.As(err, &urlErr) {
		return "Cannot reach Matomo. Check the URL and that Grafana can reach the host. " +
			"Grafana Cloud cannot reach hosts on private networks; use a public URL or Private Data Source Connect."
	}

	if strings.Contains(err.Error(), "decode Matomo response") {
		return "Matomo sent a response the plugin could not read. See the Grafana server log for details."
	}
	return "Unexpected error while connecting to Matomo. See the Grafana server log for details."
}
