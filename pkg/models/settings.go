// Package models holds the data source settings.
package models

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

const (
	DefaultCacheTTLSeconds = 300
	MaxCacheTTLSeconds     = 86400
	DefaultTimeoutSeconds  = 60
	MaxTimeoutSeconds      = 300
)

// PluginSettings mirrors jsonData (src/types.ts MatomoDataSourceOptions). Root URL and
// secure values are populated by LoadPluginSettings.
type PluginSettings struct {
	// DefaultSiteID preselects a site in new queries; 0 = none.
	DefaultSiteID int64 `json:"defaultSiteId"`
	// CacheTTLSeconds caches responses for periods that include today; nil = default, 0 = off.
	CacheTTLSeconds *int `json:"cacheTtlSeconds"`
	// TimeoutSeconds bounds one HTTP request. Matomo may archive a report on request,
	// which can take longer than Grafana's default of 30 s.
	TimeoutSeconds int `json:"timeoutSeconds"`

	TLSSkipVerify     bool `json:"tlsSkipVerify"`
	TLSAuthWithCACert bool `json:"tlsAuthWithCACert"`
	// Read by the SDK HTTP client (Private Data Source Connect).
	EnableSecureSocksProxy bool `json:"enableSecureSocksProxy"`

	// URL is the Matomo root URL as entered (trimmed); RootURL the normalized form
	// ending with "/", without index.php. Empty when the URL is invalid.
	URL     string                `json:"-"`
	RootURL string                `json:"-"`
	Secrets *SecretPluginSettings `json:"-"`
}

type SecretPluginSettings struct {
	TokenAuth string `json:"tokenAuth"`
	TLSCACert string `json:"tlsCACert"`
}

func LoadPluginSettings(source backend.DataSourceInstanceSettings) (*PluginSettings, error) {
	settings := PluginSettings{}
	if len(source.JSONData) > 0 {
		if err := json.Unmarshal(source.JSONData, &settings); err != nil {
			return nil, fmt.Errorf("could not unmarshal PluginSettings json: %w", err)
		}
	}
	if settings.CacheTTLSeconds == nil {
		ttl := DefaultCacheTTLSeconds
		settings.CacheTTLSeconds = &ttl
	}
	if *settings.CacheTTLSeconds < 0 {
		*settings.CacheTTLSeconds = 0
	}
	if *settings.CacheTTLSeconds > MaxCacheTTLSeconds {
		*settings.CacheTTLSeconds = MaxCacheTTLSeconds
	}
	if settings.TimeoutSeconds <= 0 {
		settings.TimeoutSeconds = DefaultTimeoutSeconds
	}
	if settings.TimeoutSeconds > MaxTimeoutSeconds {
		settings.TimeoutSeconds = MaxTimeoutSeconds
	}

	settings.URL = strings.TrimSpace(source.URL)
	settings.RootURL, _ = NormalizeURL(settings.URL)
	settings.Secrets = &SecretPluginSettings{
		TokenAuth: strings.TrimSpace(source.DecryptedSecureJSONData["tokenAuth"]),
		TLSCACert: source.DecryptedSecureJSONData["tlsCACert"],
	}
	return &settings, nil
}

// Errors returned by NormalizeURL / Validate. The health check shows them with the first
// letter capitalized.
var (
	ErrURLMissing     = errors.New("URL is missing")
	ErrURLScheme      = errors.New("URL must start with http:// or https://")
	ErrURLCredentials = errors.New("URL must not contain a user name or password; use the token field for authentication")
	ErrURLQuery       = errors.New("URL must not contain a query string or fragment; enter the Matomo root URL, e.g. https://example.matomo.cloud/")
	ErrTokenMissing   = errors.New("token (token_auth) is missing")
	ErrTokenFormat    = errors.New("token must not contain spaces or line breaks")
	ErrCACertMissing  = errors.New("CA certificate is missing")
	ErrDefaultSite    = errors.New("default site ID must be a positive number")
)

// NormalizeURL turns what users paste (root URL, …/index.php, with or without trailing
// slash, Matomo in a sub path) into the Matomo root URL ending with "/".
func NormalizeURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ErrURLMissing
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", ErrURLScheme
	}
	// Settings are stored in plain text and the URL is used for links in query results.
	if u.User != nil {
		return "", ErrURLCredentials
	}
	if u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
		return "", ErrURLQuery
	}
	p := strings.TrimRight(u.Path, "/")
	p = strings.TrimSuffix(p, "/index.php")
	u.Path = strings.TrimRight(p, "/") + "/"
	u.RawPath = ""
	return u.String(), nil
}

// Validate checks the settings required to talk to the Matomo API.
func (s *PluginSettings) Validate() error {
	if _, err := NormalizeURL(s.URL); err != nil {
		return err
	}
	if s.Secrets == nil || s.Secrets.TokenAuth == "" {
		return ErrTokenMissing
	}
	if strings.ContainsAny(s.Secrets.TokenAuth, " \t\r\n") {
		return ErrTokenFormat
	}
	if s.TLSAuthWithCACert && strings.TrimSpace(s.Secrets.TLSCACert) == "" {
		return ErrCACertMissing
	}
	if s.DefaultSiteID < 0 {
		return ErrDefaultSite
	}
	return nil
}
