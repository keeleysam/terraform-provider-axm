// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package fakeapple

import (
	"net/http"
	"strings"
)

// FailNext makes the next request with the given method whose path starts with pathPrefix (for example "GET", "/v1/configurations/") fail with the given HTTP status instead of being served, so tests can break one step of a multi-request operation. The request is still recorded.
func (s *Server) FailNext(method, pathPrefix string, status int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failNext == nil {
		s.failNext = map[string]int{}
	}
	s.failNext[method+" "+pathPrefix] = status
}

// dropConnection is the status DropNext queues: the connection is closed without a response.
const dropConnection = -1

// DropNext makes the next request with the given method whose path starts with pathPrefix fail like a network failure: the fake closes the connection without answering, so the client never learns whether Apple acted on it.
func (s *Server) DropNext(method, pathPrefix string) {
	s.FailNext(method, pathPrefix, dropConnection)
}

// writeFailure answers a request FailNext or DropNext matched.
func (s *Server) writeFailure(w http.ResponseWriter, status int) {
	if status == dropConnection {
		if hj, ok := w.(http.Hijacker); ok {
			if conn, _, err := hj.Hijack(); err == nil {
				_ = conn.Close()
				return
			}
		}
		s.t.Errorf("fakeapple: cannot drop the connection")
		return
	}
	s.writeError(w, status, "FORBIDDEN_ERROR", "This request is forbidden for security reasons", "fakeapple: injected failure")
}

// takeFailure returns and clears the failure FailNext queued for a request, if any. The caller holds s.mu.
func (s *Server) takeFailure(method, path string) (int, bool) {
	for key, status := range s.failNext {
		m, prefix, _ := strings.Cut(key, " ")
		if m == method && strings.HasPrefix(path, prefix) {
			delete(s.failNext, key)
			return status, true
		}
	}
	return 0, false
}
