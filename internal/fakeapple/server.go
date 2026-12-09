// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

/*
Package fakeapple is an in-memory fake of the Apple Business API for provider tests. It speaks the same JSON:API wire format as Apple, including the error bodies the client parses into *client.APIError, and reproduces the Apple behaviors verified against a live organization (default product family conflicts, delete refusals, 404 for an unassigned device, asynchronous activities).

All state lives in maps on Server behind one mutex, which every request holds for its whole duration. The fake never returns 429 or 5xx; retry behavior is tested in the client package.

Each resource lives in its own file with its state, its test helpers and a method returning its routes. Adding a resource means a new file plus one line in Server.routeTable and, if it keeps state, a field on Server and its initialization in New.
*/
package fakeapple

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json/v2"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	tokenPath = "/auth/oauth2/token"

	// audience is the only client assertion audience Apple accepts, at either token URL.
	audience = "https://account.apple.com/auth/oauth2/v2/token"

	defaultPageLimit = 100
	maxPageLimit     = 1000
)

// Request is one request the fake received, in arrival order. Body is empty for the token endpoint so assertions are never kept.
type Request struct {
	Method string
	Path   string
	Query  url.Values
	Body   string
}

// Server is a running fake of the Apple Business API. URL is the API base URL (AXM_API_BASE_URL) and TokenURL the OAuth token endpoint (AXM_TOKEN_URL).
type Server struct {
	URL      string
	TokenURL string

	t   testing.TB
	srv *httptest.Server

	mu       sync.Mutex
	requests []Request
	tokens   map[string]bool
	failNext map[string]int

	tokenThrottle   int
	tokenRetryAfter string

	mdmServers     map[string]*mdmServer
	mdmServerOrder []string

	orgDevices     map[string]*orgDevice
	orgDeviceOrder []string

	mdmDevices     map[string]*MdmDevice
	mdmDeviceOrder []string

	activities      map[string]*activity
	activityOrder   []string
	activityOutcome string
	activitiesHeld  bool

	blueprints         map[string]*blueprint
	blueprintOrder     []string
	blueprintLagCreate bool

	configurations        map[string]*configuration
	configurationOrder    []string
	configurationReformat bool

	webhooks          map[string]*webhook
	webhookOrder      []string
	webhookDeliveries map[string][]*webhookDelivery
	webhookPings      map[string]int
	redeliveries      []string
	redeliveryOutcome RedeliveryOutcome

	commandExecutions     map[string]*commandExecution
	commandExecutionOrder []string
	commandOutcomes       map[string]commandOutcome
	commandCountsOmitted  bool
}

// route is one handler registration. Patterns use net/http.ServeMux syntax ("GET /v1/mdmServers/{id}"). Routes under /v1/ require a bearer token from the fake's token endpoint; public routes (the token endpoint, signed download URLs) do not.
type route struct {
	pattern string
	handler http.HandlerFunc
	public  bool
}

// New starts a fake Apple API that is shut down when the test ends.
func New(t testing.TB) *Server {
	t.Helper()
	s := &Server{
		t:              t,
		tokens:         map[string]bool{},
		mdmServers:     map[string]*mdmServer{},
		orgDevices:     map[string]*orgDevice{},
		mdmDevices:     map[string]*MdmDevice{},
		activities:     map[string]*activity{},
		blueprints:     map[string]*blueprint{},
		configurations: map[string]*configuration{},
		webhooks:       map[string]*webhook{},

		webhookDeliveries: map[string][]*webhookDelivery{},
		webhookPings:      map[string]int{},
		redeliveryOutcome: RedeliveryOutcome{DeliveryState: "SUCCEEDED", HTTPStatusCode: http.StatusOK, ResponseBody: "OK"},
		commandExecutions: map[string]*commandExecution{},
		commandOutcomes:   map[string]commandOutcome{},
		activityOutcome:   "COMPLETED_WITH_SUCCESS",
	}

	mux := http.NewServeMux()
	for _, rt := range s.routeTable() {
		h := rt.handler
		if !rt.public {
			h = s.requireToken(h)
		}
		mux.HandleFunc(rt.pattern, h)
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		s.writeError(w, http.StatusNotFound, "NOT_FOUND", "The specified resource does not exist", fmt.Sprintf("fakeapple has no route for %s %s", r.Method, r.URL.Path))
	})

	s.srv = httptest.NewServer(s.record(mux))
	t.Cleanup(s.srv.Close)
	s.URL = s.srv.URL
	s.TokenURL = s.srv.URL + tokenPath
	return s
}

// routeTable lists every resource's routes. New resources add their route method here.
func (s *Server) routeTable() []route {
	return slices.Concat(
		[]route{{pattern: "POST " + tokenPath, handler: s.token, public: true}},
		s.mdmServerRoutes(),
		s.orgDeviceRoutes(),
		s.mdmDeviceRoutes(),
		s.activityRoutes(),
		s.blueprintRoutes(),
		s.configurationRoutes(),
		s.webhookRoutes(),
		s.webhookDeliveryRoutes(),
		s.webhookActionRoutes(),
		s.mdmCommandRoutes(),
		s.emptyCollectionRoutes(),
	)
}

// Requests returns a copy of every request received so far.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.requests)
}

// CountRequests counts requests whose method equals method (any method when empty) and whose path starts with pathPrefix.
func (s *Server) CountRequests(method, pathPrefix string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, r := range s.requests {
		if (method == "" || r.Method == method) && strings.HasPrefix(r.Path, pathPrefix) {
			n++
		}
	}
	return n
}

// TokenRequests counts the requests the token endpoint has received, throttled ones included.
func (s *Server) TokenRequests() int {
	return s.CountRequests(http.MethodPost, tokenPath)
}

// ThrottleTokens makes the next n token requests fail the way Apple's token endpoint does once an API account asks for too many tokens: HTTP 429 with {"error":"invalid_request","error_description":"Too many requests"} and, when retryAfter is not empty, a Retry-After header with that value.
func (s *Server) ThrottleTokens(n int, retryAfter string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tokenThrottle = n
	s.tokenRetryAfter = retryAfter
}

// IssueToken registers and returns an access token the fake accepts on /v1/ routes without a token request, standing in for a token fetched earlier and supplied to the provider through AXM_ACCESS_TOKEN.
func (s *Server) IssueToken() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	tok := "fake-access-token-" + randomHex(16)
	s.tokens[tok] = true
	return tok
}

// PrivateKeyPEM returns a freshly generated P-256 private key in PEM form, the shape of the key Apple issues for API accounts. The fake accepts assertions signed by any key.
func PrivateKeyPEM(t testing.TB) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("fakeapple: generate key: %v", err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("fakeapple: marshal key: %v", err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
}

// record logs each request, then serves it with the state mutex held.
func (s *Server) record(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(body))

		s.mu.Lock()
		defer s.mu.Unlock()

		req := Request{Method: r.Method, Path: r.URL.Path, Query: r.URL.Query()}
		if r.URL.Path != tokenPath {
			req.Body = string(body)
		}
		s.requests = append(s.requests, req)
		if status, ok := s.takeFailure(r.Method, r.URL.Path); ok {
			s.writeFailure(w, status)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requireToken rejects requests without a bearer token issued by the fake's token endpoint.
func (s *Server) requireToken(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || !s.tokens[tok] {
			s.writeError(w, http.StatusUnauthorized, "NOT_AUTHORIZED", "Authentication credentials are missing or invalid.", "Provide a properly configured and signed bearer token, and make sure that it has not expired.")
			return
		}
		next(w, r)
	}
}

// token implements Apple's client-credentials token endpoint. Requests queued by ThrottleTokens get a 429 first. Otherwise it checks the form fields and the assertion's header and claims (alg ES256, kid, aud, sub) but not its signature, so any well-formed ES256 assertion is accepted.
func (s *Server) token(w http.ResponseWriter, r *http.Request) {
	if s.tokenThrottle > 0 {
		s.tokenThrottle--
		if s.tokenRetryAfter != "" {
			w.Header().Set("Retry-After", s.tokenRetryAfter)
		}
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "invalid_request", "error_description": "Too many requests"})
		return
	}
	if err := r.ParseForm(); err != nil {
		writeOAuthError(w, "invalid_request")
		return
	}
	clientID := r.PostForm.Get("client_id")
	scope := r.PostForm.Get("scope")
	if r.PostForm.Get("grant_type") != "client_credentials" ||
		r.PostForm.Get("client_assertion_type") != "urn:ietf:params:oauth:client-assertion-type:jwt-bearer" ||
		clientID == "" || (scope != "business.api" && scope != "school.api") {
		writeOAuthError(w, "invalid_request")
		return
	}
	if !validAssertion(r.PostForm.Get("client_assertion"), clientID) {
		writeOAuthError(w, "invalid_client")
		return
	}

	tok := "fake-access-token-" + randomHex(16)
	s.tokens[tok] = true
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": tok,
		"token_type":   "Bearer",
		"expires_in":   3600,
		"scope":        scope,
	})
}

func validAssertion(assertion, clientID string) bool {
	parts := strings.Split(assertion, ".")
	if len(parts) != 3 || parts[2] == "" {
		return false
	}
	var header struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	var claims struct {
		Sub string `json:"sub"`
		Aud any    `json:"aud"`
	}
	if decodeSegment(parts[0], &header) != nil || decodeSegment(parts[1], &claims) != nil {
		return false
	}
	if header.Alg != "ES256" || header.Kid == "" || claims.Sub != clientID {
		return false
	}
	switch aud := claims.Aud.(type) {
	case string:
		return aud == audience
	case []any:
		return slices.Contains(aud, any(audience))
	}
	return false
}

func decodeSegment(seg string, v any) error {
	raw, err := base64.RawURLEncoding.DecodeString(seg)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, v)
}

func writeOAuthError(w http.ResponseWriter, code string) {
	writeJSON(w, http.StatusBadRequest, map[string]any{"error": code})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.MarshalWrite(w, v)
}

// writeError writes a JSON:API error document in Apple's shape.
func (s *Server) writeError(w http.ResponseWriter, status int, code, title, detail string) {
	writeJSON(w, status, map[string]any{
		"errors": []any{map[string]any{
			"id":     newUUID(),
			"status": strconv.Itoa(status),
			"code":   code,
			"title":  title,
			"detail": detail,
		}},
	})
}

func (s *Server) notFound(w http.ResponseWriter, resourceType, id string) {
	s.writeError(w, http.StatusNotFound, "NOT_FOUND", "The specified resource does not exist", fmt.Sprintf("There is no resource of type '%s' with id '%s'", resourceType, id))
}

func (s *Server) stateError(w http.ResponseWriter, detail string) {
	s.writeError(w, http.StatusConflict, "STATE_ERROR", "The request cannot be fulfilled because of the state of another resource.", detail)
}

func (s *Server) entityError(w http.ResponseWriter, code, detail string) {
	s.writeError(w, http.StatusConflict, "ENTITY_ERROR."+code, "The provided entity is invalid", detail)
}

func (s *Server) parameterError(w http.ResponseWriter, detail string) {
	s.writeError(w, http.StatusBadRequest, "PARAMETER_ERROR.INVALID", "A parameter has an invalid value", detail)
}

// decodeBody decodes a JSON request body, rejecting members the target type does not declare so a provider sending an unmodeled field fails loudly. It writes a 400 and returns false on failure.
func (s *Server) decodeBody(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.UnmarshalRead(r.Body, v, json.RejectUnknownMembers(true)); err != nil {
		s.writeError(w, http.StatusBadRequest, "ENTITY_ERROR.INVALID", "The request entity is invalid", "fakeapple could not decode the request body: "+err.Error())
		return false
	}
	return true
}

// unknownFilter writes a 400 and returns true when the request has a filter[...] parameter outside allowed, so endpoints fail loudly on filters the fake does not implement.
func (s *Server) unknownFilter(w http.ResponseWriter, r *http.Request, allowed ...string) bool {
	for key := range r.URL.Query() {
		if strings.HasPrefix(key, "filter[") && !slices.Contains(allowed, key) {
			s.parameterError(w, fmt.Sprintf("'%s' is not a filter fakeapple implements", key))
			return true
		}
	}
	return false
}

// paginate returns the slice bounds for the requested page of total items and the meta and links members of the list document. Cursors are opaque base64 offsets. It writes a 400 and returns ok=false for a bad limit or cursor.
func (s *Server) paginate(w http.ResponseWriter, r *http.Request, total int) (start, end int, meta, links map[string]any, ok bool) {
	q := r.URL.Query()
	limit := defaultPageLimit
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxPageLimit {
			s.parameterError(w, fmt.Sprintf("'%s' is not a valid limit, it must be between 1 and %d", v, maxPageLimit))
			return 0, 0, nil, nil, false
		}
		limit = n
	}
	if c := q.Get("cursor"); c != "" {
		raw, err := base64.RawURLEncoding.DecodeString(c)
		n, convErr := strconv.Atoi(strings.TrimPrefix(string(raw), "offset:"))
		if err != nil || convErr != nil || n < 0 || n > total {
			s.parameterError(w, fmt.Sprintf("'%s' is not a valid cursor", c))
			return 0, 0, nil, nil, false
		}
		start = n
	}
	end = min(start+limit, total)

	paging := map[string]any{"limit": limit}
	links = map[string]any{"self": s.URL + r.URL.RequestURI()}
	if end < total {
		next := base64.RawURLEncoding.EncodeToString([]byte("offset:" + strconv.Itoa(end)))
		paging["nextCursor"] = next
		nq := r.URL.Query()
		nq.Set("cursor", next)
		links["next"] = s.URL + r.URL.Path + "?" + nq.Encode()
	}
	return start, end, map[string]any{"paging": paging}, links, true
}

const timestampLayout = "2006-01-02T15:04:05.000Z"

func now() string {
	return time.Now().UTC().Format(timestampLayout)
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func newUUID() string {
	var u [16]byte
	_, _ = rand.Read(u[:])
	u[6] = (u[6] & 0x0f) | 0x40
	u[8] = (u[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", u[0:4], u[4:6], u[6:8], u[8:10], u[10:16])
}
