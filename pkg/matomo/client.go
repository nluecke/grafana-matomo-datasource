// Package matomo implements a read-only client for the Matomo Reporting HTTP API.
package matomo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	defaultMaxRetries = 3
	baseBackoff       = 500 * time.Millisecond
	maxBackoff        = 10 * time.Second
	// MaxResponseBytes caps a single API response; larger responses are an error,
	// never silently truncated.
	MaxResponseBytes = 64 << 20
)

// APIError is an error reported by Matomo, either as {"result":"error"} (which Matomo
// also sends with HTTP 200, e.g. for an invalid period or segment) or as a non-2xx
// JSON response.
type APIError struct {
	StatusCode int
	Message    string
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("Matomo API error (HTTP %d): %s", e.StatusCode, e.Message)
	}
	return fmt.Sprintf("Matomo API error (HTTP %d)", e.StatusCode)
}

// UnexpectedResponseError is returned when the URL does not answer like the Matomo API:
// a web page (wrong path, login page, reverse proxy), the Matomo installer, or an
// unparsable body.
type UnexpectedResponseError struct {
	StatusCode  int
	ContentType string
	// Installer is true when Matomo answers with its installation wizard.
	Installer bool
}

func (e *UnexpectedResponseError) Error() string {
	if e.Installer {
		return fmt.Sprintf("Matomo is not installed yet (HTTP %d, installer page)", e.StatusCode)
	}
	return fmt.Sprintf("unexpected response from Matomo (HTTP %d, content type %q)", e.StatusCode, e.ContentType)
}

// ErrResponseTooLarge is returned when a response exceeds MaxResponseBytes.
var ErrResponseTooLarge = errors.New("response from Matomo is too large")

// Options tune retries.
type Options struct {
	// MaxRetries for 429, 502, 503 and 504 responses. Negative disables retries.
	MaxRetries int
}

// Client talks to one Matomo instance. It is safe for concurrent use.
type Client struct {
	endpoint   string
	token      string
	httpClient *http.Client
	maxRetries int
	sleep      func(context.Context, time.Duration) error
}

// NewClient creates a client. rootURL is the Matomo root (e.g. https://example.matomo.cloud/
// or https://example.org/analytics/); the client posts to rootURL + "index.php".
func NewClient(rootURL, token string, httpClient *http.Client, opts ...Options) *Client {
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	o := Options{MaxRetries: defaultMaxRetries}
	if len(opts) > 0 {
		o = opts[0]
	}
	return &Client{
		endpoint:   strings.TrimRight(rootURL, "/") + "/index.php",
		token:      token,
		httpClient: httpClient,
		maxRetries: max(o.MaxRetries, 0),
		sleep:      sleepContext,
	}
}

// Call invokes one API method and decodes the JSON result into out (if non-nil).
// params must not contain module, method, format or token_auth.
func (c *Client) Call(ctx context.Context, method string, params url.Values, out any) error {
	body, err := c.CallRaw(ctx, method, params)
	if err != nil {
		return err
	}
	return decode(body, out)
}

// CallRaw invokes one API method and returns the raw JSON body. The body has already
// been checked for {"result":"error"}.
func (c *Client) CallRaw(ctx context.Context, method string, params url.Values) ([]byte, error) {
	if err := CheckCall(method, params); err != nil {
		return nil, err
	}
	form := url.Values{}
	for k, vs := range params {
		form[k] = append([]string(nil), vs...)
	}
	form.Set("module", "API")
	form.Set("method", method)
	form.Set("format", "JSON")
	// Raw numbers instead of "42%" / "4 min 3s".
	if form.Get("format_metrics") == "" {
		form.Set("format_metrics", "0")
	}
	// Error messages are translated otherwise; health check texts rely on English.
	form.Set("language", "en")
	// The token only ever travels in the POST body: tokens created with "only allow
	// secure requests" are rejected in the query string, and URLs end up in logs.
	form.Set("token_auth", c.token)
	return c.send(ctx, []byte(form.Encode()))
}

func (c *Client) send(ctx context.Context, payload []byte) ([]byte, error) {
	for attempt := 0; ; attempt++ {
		body, retryAfter, err := c.sendOnce(ctx, payload)
		if err == nil {
			return body, nil
		}
		var apiErr *APIError
		if attempt >= c.maxRetries || !errors.As(err, &apiErr) || !retryable(apiErr.StatusCode) {
			return nil, err
		}
		wait := min(baseBackoff<<attempt, maxBackoff)
		if retryAfter > 0 {
			wait = min(retryAfter, maxBackoff)
		}
		if err := c.sleep(ctx, wait); err != nil {
			return nil, err
		}
	}
}

func (c *Client) sendOnce(ctx context.Context, payload []byte) ([]byte, time.Duration, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close() //nolint:errcheck

	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxResponseBytes+1))
	if err != nil {
		return nil, 0, err
	}
	if len(body) > MaxResponseBytes {
		return nil, 0, ErrResponseTooLarge
	}

	contentType := resp.Header.Get("Content-Type")
	mt, _, _ := mime.ParseMediaType(contentType)
	if mt != "application/json" {
		if retryable(resp.StatusCode) {
			// Proxies and Matomo Cloud answer rate limits / outages with HTML.
			return nil, parseRetryAfter(resp.Header.Get("Retry-After")), &APIError{StatusCode: resp.StatusCode}
		}
		return nil, 0, &UnexpectedResponseError{
			StatusCode:  resp.StatusCode,
			ContentType: contentType,
			Installer:   bytes.Contains(body, []byte("installation: true")),
		}
	}

	if msg, isErr := errorResult(body); isErr {
		return nil, parseRetryAfter(resp.Header.Get("Retry-After")), &APIError{StatusCode: resp.StatusCode, Message: msg}
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, parseRetryAfter(resp.Header.Get("Retry-After")), &APIError{StatusCode: resp.StatusCode}
	}
	return body, 0, nil
}

// errorResult detects Matomo's error envelope {"result":"error","message":"…"}.
func errorResult(body []byte) (string, bool) {
	b := bytes.TrimSpace(body)
	if len(b) == 0 || b[0] != '{' {
		return "", false
	}
	var e struct {
		Result  string `json:"result"`
		Message string `json:"message"`
	}
	if json.Unmarshal(b, &e) != nil || e.Result != "error" {
		return "", false
	}
	return e.Message, true
}

func retryable(status int) bool {
	switch status {
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

func parseRetryAfter(v string) time.Duration {
	if v == "" {
		return 0
	}
	if s, err := strconv.Atoi(v); err == nil && s > 0 {
		return time.Duration(s) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		return time.Until(t)
	}
	return 0
}

func sleepContext(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func decode(body []byte, out any) error {
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("decode Matomo response: %w", err)
	}
	return nil
}
