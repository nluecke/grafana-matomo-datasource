package matomo

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
)

// MaxBulkCalls bounds the calls bundled into one API.getBulkRequest.
const MaxBulkCalls = 25

// BulkCall is one API call of a bulk request.
type BulkCall struct {
	Method string
	Params url.Values
}

// Bulk runs several API calls in one API.getBulkRequest. Matomo answers with one result
// per call in request order; a failing call yields {"result":"error"} at its position
// while the others succeed. errs[i] is set for those calls. err is set when the request
// as a whole failed; callers may then fall back to single calls.
func (c *Client) Bulk(ctx context.Context, calls []BulkCall) (bodies [][]byte, errs []error, err error) {
	if len(calls) == 0 || len(calls) > MaxBulkCalls {
		return nil, nil, fmt.Errorf("%w: %d calls in %s", ErrNotAllowed, len(calls), BulkMethod)
	}
	outer := url.Values{}
	for i, call := range calls {
		inner := url.Values{}
		for k, vs := range call.Params {
			inner[k] = append([]string(nil), vs...)
		}
		inner.Set("method", call.Method)
		if inner.Get("format_metrics") == "" {
			inner.Set("format_metrics", "0")
		}
		inner.Set("language", "en")
		outer.Set("urls["+strconv.Itoa(i)+"]", inner.Encode())
	}
	body, err := c.CallRaw(ctx, BulkMethod, outer)
	if err != nil {
		return nil, nil, err
	}
	var items []json.RawMessage
	if err := json.Unmarshal(body, &items); err != nil {
		return nil, nil, fmt.Errorf("decode %s: %w", BulkMethod, err)
	}
	if len(items) != len(calls) {
		return nil, nil, fmt.Errorf("%s returned %d results for %d calls", BulkMethod, len(items), len(calls))
	}
	bodies = make([][]byte, len(items))
	errs = make([]error, len(items))
	for i, item := range items {
		if msg, isErr := errorResult(item); isErr {
			errs[i] = &APIError{StatusCode: 200, Message: msg}
			continue
		}
		bodies[i] = item
	}
	return bodies, errs, nil
}
