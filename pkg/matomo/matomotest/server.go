// Package matomotest provides a fake Matomo API server for tests.
package matomotest

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
)

// Key is the token_auth value the fake server accepts.
const Key = "0123456789abcdef0123456789abcdef"

// Response is a canned answer for one API method.
type Response struct {
	Status      int    // default 200
	ContentType string // default application/json; charset=utf-8
	Body        string
}

// Request is a recorded request.
type Request struct {
	Method   string // HTTP method
	RawQuery string
	Form     url.Values // POST body
}

// Server is a fake Matomo. Unknown API methods answer like Matomo (HTTP 400 JSON error).
type Server struct {
	*httptest.Server

	mu        sync.Mutex
	responses map[string][]Response
	requests  []Request
	inner     []url.Values
}

// New starts a fake server; close it with Close.
func New() *Server {
	s := &Server{responses: map[string][]Response{}}
	s.Server = httptest.NewServer(http.HandlerFunc(s.handle))
	return s
}

// On registers responses for an API method. Several responses are returned in order;
// the last one repeats.
func (s *Server) On(method string, rs ...Response) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.responses[method] = rs
}

// OnJSON registers a 200 JSON body for an API method.
func (s *Server) OnJSON(method, body string) {
	s.On(method, Response{Body: body})
}

// Requests returns all recorded requests.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.requests...)
}

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	post := url.Values{}
	if r.Method == http.MethodPost {
		post = r.PostForm
	}
	s.mu.Lock()
	s.requests = append(s.requests, Request{Method: r.Method, RawQuery: r.URL.RawQuery, Form: post})
	s.mu.Unlock()

	if r.URL.Path != "/index.php" {
		w.Header().Set("Content-Type", "text/html; charset=iso-8859-1")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("<html><body>Not Found</body></html>"))
		return
	}
	if post.Get("token_auth") != Key {
		writeJSON(w, http.StatusUnauthorized, `{"result":"error","message":"Unable to authenticate with the provided token. It is either invalid or expired."}`)
		return
	}
	method := post.Get("method")
	resp, ok := s.next(method)
	if !ok && method == bulkMethod {
		writeJSON(w, http.StatusOK, s.bulk(post))
		return
	}
	if !ok {
		writeJSON(w, http.StatusBadRequest, `{"result":"error","message":"The method does not exist."}`)
		return
	}
	status := resp.Status
	if status == 0 {
		status = http.StatusOK
	}
	ct := resp.ContentType
	if ct == "" {
		ct = "application/json; charset=utf-8"
	}
	w.Header().Set("Content-Type", ct)
	w.WriteHeader(status)
	_, _ = w.Write([]byte(resp.Body))
}

const bulkMethod = "API.getBulkRequest"

// next pops the next registered response of a method.
func (s *Server) next(method string) (Response, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rs := s.responses[method]
	if len(rs) == 0 {
		return Response{}, false
	}
	if len(rs) > 1 {
		s.responses[method] = rs[1:]
	}
	return rs[0], true
}

// bulk answers API.getBulkRequest like Matomo: one result per urls[i] in order, with the
// responses registered for the inner methods; unknown methods yield an error object.
func (s *Server) bulk(post url.Values) string {
	var items []string
	for i := 0; ; i++ {
		raw, ok := post["urls["+strconv.Itoa(i)+"]"]
		if !ok {
			break
		}
		inner, _ := url.ParseQuery(raw[0])
		s.mu.Lock()
		s.inner = append(s.inner, inner)
		s.mu.Unlock()
		resp, ok := s.next(inner.Get("method"))
		if !ok {
			items = append(items, `{"result":"error","message":"The method does not exist."}`)
			continue
		}
		items = append(items, resp.Body)
	}
	return "[" + strings.Join(items, ",") + "]"
}

// BulkItems returns the inner calls of all bulk requests.
func (s *Server) BulkItems() []url.Values {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]url.Values(nil), s.inner...)
}

func writeJSON(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}
