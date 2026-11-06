package matomo

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// FlexInt decodes integers that Matomo sends either as JSON numbers or as strings
// (e.g. with flat=1 or on older versions).
type FlexInt int64

func (f *FlexInt) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if bytes.Equal(b, []byte("null")) || len(b) == 0 {
		*f = 0
		return nil
	}
	s := string(b)
	if b[0] == '"' {
		var err error
		if s, err = strconv.Unquote(s); err != nil {
			return err
		}
		if s == "" {
			*f = 0
			return nil
		}
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return fmt.Errorf("not an integer: %q", s)
	}
	*f = FlexInt(n)
	return nil
}

// Site is one entry of SitesManager.getSitesWithAtLeastViewAccess.
type Site struct {
	ID       FlexInt `json:"idsite"`
	Name     string  `json:"name"`
	MainURL  string  `json:"main_url"`
	Timezone string  `json:"timezone"`
	Currency string  `json:"currency"`
	Created  string  `json:"ts_created"`
}

// Version returns the Matomo version string, e.g. "5.14.2".
func (c *Client) Version(ctx context.Context) (string, error) {
	var v struct {
		Value string `json:"value"`
	}
	if err := c.Call(ctx, "API.getMatomoVersion", nil, &v); err != nil {
		return "", err
	}
	if v.Value == "" {
		return "", &UnexpectedResponseError{StatusCode: 200, ContentType: "application/json"}
	}
	return v.Value, nil
}

// Sites returns all sites the token has at least view access to.
func (c *Client) Sites(ctx context.Context) ([]Site, error) {
	var sites []Site
	if err := c.Call(ctx, "SitesManager.getSitesWithAtLeastViewAccess", nil, &sites); err != nil {
		return nil, err
	}
	return sites, nil
}

// AdminSiteIDs returns the ids of sites the token can administer. The plugin only reads,
// so a non-empty result means the token has more rights than needed.
func (c *Client) AdminSiteIDs(ctx context.Context) ([]int64, error) {
	var ids []FlexInt
	if err := c.Call(ctx, "SitesManager.getSitesIdWithAdminAccess", nil, &ids); err != nil {
		return nil, err
	}
	out := make([]int64, len(ids))
	for i, id := range ids {
		out[i] = int64(id)
	}
	return out, nil
}

// MajorVersion parses the major version of a Matomo version string ("6.1.0-alpha" → 6).
func MajorVersion(v string) int {
	major, _, _ := strings.Cut(v, ".")
	n, err := strconv.Atoi(major)
	if err != nil {
		return 0
	}
	return n
}

// Params is a small helper to build url.Values from key/value pairs.
func Params(kv ...string) url.Values {
	v := url.Values{}
	for i := 0; i+1 < len(kv); i += 2 {
		v.Set(kv[i], kv[i+1])
	}
	return v
}
