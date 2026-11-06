package models

import (
	"errors"
	"testing"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

func TestNormalizeURL(t *testing.T) {
	ok := map[string]string{
		"https://example.matomo.cloud":              "https://example.matomo.cloud/",
		"https://example.matomo.cloud/":             "https://example.matomo.cloud/",
		"https://example.matomo.cloud/index.php":    "https://example.matomo.cloud/",
		" https://example.org/analytics/index.php ": "https://example.org/analytics/",
		"https://example.org/analytics":             "https://example.org/analytics/",
		"https://example.org/analytics//":           "https://example.org/analytics/",
		"http://matomo:8080/":                       "http://matomo:8080/",
		"https://example.org/a%20b/":                "https://example.org/a%20b/",
		"HTTPS://Example.org/stats/index.php/":      "https://Example.org/stats/",
	}
	for in, want := range ok {
		got, err := NormalizeURL(in)
		if err != nil || got != want {
			t.Errorf("NormalizeURL(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	bad := map[string]error{
		"":                             ErrURLMissing,
		"example.org":                  ErrURLScheme,
		"ftp://example.org/":           ErrURLScheme,
		"https://":                     ErrURLScheme,
		"https://user:pw@example.org/": ErrURLCredentials,
		"https://user@example.org/":    ErrURLCredentials,
		"https://example.org/index.php?module=API": ErrURLQuery,
		"https://example.org/?":                    ErrURLQuery,
		"https://example.org/#/dashboard":          ErrURLQuery,
	}
	for in, want := range bad {
		if _, err := NormalizeURL(in); !errors.Is(err, want) {
			t.Errorf("NormalizeURL(%q) error = %v, want %v", in, err, want)
		}
	}
}

func load(t *testing.T, url, jsonData string, secure map[string]string) *PluginSettings {
	t.Helper()
	s, err := LoadPluginSettings(backend.DataSourceInstanceSettings{
		URL: url, JSONData: []byte(jsonData), DecryptedSecureJSONData: secure,
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestLoadDefaultsAndLimits(t *testing.T) {
	s := load(t, "https://example.org/index.php", `{}`, map[string]string{"tokenAuth": " abc \n"})
	if *s.CacheTTLSeconds != DefaultCacheTTLSeconds || s.TimeoutSeconds != DefaultTimeoutSeconds {
		t.Errorf("defaults: ttl %d timeout %d", *s.CacheTTLSeconds, s.TimeoutSeconds)
	}
	if s.RootURL != "https://example.org/" || s.Secrets.TokenAuth != "abc" {
		t.Errorf("root %q token trimmed %q", s.RootURL, s.Secrets.TokenAuth)
	}
	if err := s.Validate(); err != nil {
		t.Errorf("Validate: %v", err)
	}

	s = load(t, "https://example.org/", `{"cacheTtlSeconds":0,"timeoutSeconds":9999,"defaultSiteId":3}`, map[string]string{"tokenAuth": "abc"})
	if *s.CacheTTLSeconds != 0 || s.TimeoutSeconds != MaxTimeoutSeconds || s.DefaultSiteID != 3 {
		t.Errorf("limits: ttl %d timeout %d site %d", *s.CacheTTLSeconds, s.TimeoutSeconds, s.DefaultSiteID)
	}
	s = load(t, "https://example.org/", `{"cacheTtlSeconds":-5}`, map[string]string{"tokenAuth": "abc"})
	if *s.CacheTTLSeconds != 0 {
		t.Errorf("negative TTL must clamp to 0, got %d", *s.CacheTTLSeconds)
	}
}

func TestValidate(t *testing.T) {
	cases := []struct {
		url, json string
		secure    map[string]string
		want      error
	}{
		{"", `{}`, map[string]string{"tokenAuth": "abc"}, ErrURLMissing},
		{"https://u:p@example.org/", `{}`, map[string]string{"tokenAuth": "abc"}, ErrURLCredentials},
		{"https://example.org/", `{}`, nil, ErrTokenMissing},
		{"https://example.org/", `{}`, map[string]string{"tokenAuth": "   "}, ErrTokenMissing},
		{"https://example.org/", `{}`, map[string]string{"tokenAuth": "ab cd"}, ErrTokenFormat},
		{"https://example.org/", `{"tlsAuthWithCACert":true}`, map[string]string{"tokenAuth": "abc"}, ErrCACertMissing},
		{"https://example.org/", `{"defaultSiteId":-1}`, map[string]string{"tokenAuth": "abc"}, ErrDefaultSite},
		{"https://example.org/", `{"tlsAuthWithCACert":true}`, map[string]string{"tokenAuth": "abc", "tlsCACert": "-----BEGIN CERTIFICATE-----"}, nil},
	}
	for i, c := range cases {
		err := load(t, c.url, c.json, c.secure).Validate()
		if !errors.Is(err, c.want) {
			t.Errorf("case %d: got %v, want %v", i, err, c.want)
		}
	}
}

func TestInvalidJSON(t *testing.T) {
	_, err := LoadPluginSettings(backend.DataSourceInstanceSettings{JSONData: []byte(`{`)})
	if err == nil {
		t.Fatal("want error for invalid jsonData")
	}
}
