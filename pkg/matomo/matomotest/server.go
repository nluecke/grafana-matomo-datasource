// Package matomotest provides a fake Matomo API server for tests.
package matomotest

import (
	"net/http"
	"net/http/httptest"
	"net/url"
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
	s.mu.Lock()
	rs := s.responses[method]
	var resp Response
	if len(rs) > 0 {
		resp = rs[0]
		if len(rs) > 1 {
			s.responses[method] = rs[1:]
		}
	}
	s.mu.Unlock()
	if len(rs) == 0 {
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

func writeJSON(w http.ResponseWriter, status int, body string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(body))
}
