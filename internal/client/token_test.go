// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/neilmartin83/terraform-provider-axm/internal/fakeapple"
)

// tokenEndpoint is an httptest OAuth token endpoint that counts requests and hands out a distinct access token each time.
type tokenEndpoint struct {
	server     *httptest.Server
	requests   atomic.Int32
	mu         sync.Mutex
	assertions []string
}

func newTokenEndpoint(t *testing.T, expiresIn int) *tokenEndpoint {
	t.Helper()
	e := &tokenEndpoint{}
	e.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := e.requests.Add(1)
		if err := r.ParseForm(); err != nil {
			t.Errorf("failed to parse token request form: %v", err)
		}
		e.mu.Lock()
		e.assertions = append(e.assertions, r.PostForm.Get("client_assertion"))
		e.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"access_token":"token-%d","token_type":"Bearer","expires_in":%d,"scope":"business.api"}`, n, expiresIn)
	}))
	t.Cleanup(e.server.Close)
	return e
}

func newTokenTestClient(t *testing.T, tokenURL string) *Client {
	t.Helper()
	c, err := New(ClientOptions{
		BaseURL:    "https://api-business.apple.com",
		TokenURL:   tokenURL,
		TeamID:     "TEAM123",
		ClientID:   "CLIENT456",
		KeyID:      "KEY789",
		Scope:      "business.api",
		PrivateKey: string(generateTestP8Key(t)),
	})
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}
	return c
}

func TestTokenNoDiskWrites(t *testing.T) {
	tmpDir := t.TempDir()
	homeDir := t.TempDir()
	t.Setenv("TMPDIR", tmpDir)
	t.Setenv("HOME", homeDir)

	endpoint := newTokenEndpoint(t, 3600)
	c := newTokenTestClient(t, endpoint.server.URL)

	if _, err := c.tokenSource.Token(context.Background()); err != nil {
		t.Fatalf("Token returned error: %v", err)
	}

	for _, dir := range []string{tmpDir, homeDir} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("failed to read %s: %v", dir, err)
		}
		if len(entries) != 0 {
			names := make([]string, 0, len(entries))
			for _, e := range entries {
				names = append(names, e.Name())
			}
			t.Errorf("expected %s to stay empty, found %v", dir, names)
		}
	}
}

func TestTokenRefreshInMemory(t *testing.T) {
	endpoint := newTokenEndpoint(t, 3600)
	c := newTokenTestClient(t, endpoint.server.URL)

	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	c.tokenSource.now = func() time.Time { return now }
	ctx := context.Background()

	first, err := c.tokenSource.Token(ctx)
	if err != nil {
		t.Fatalf("first Token returned error: %v", err)
	}
	if got := endpoint.requests.Load(); got != 1 {
		t.Fatalf("expected 1 token request after first call, got %d", got)
	}

	now = now.Add(time.Hour - tokenRefreshBuffer - time.Second)
	if _, err := c.tokenSource.Token(ctx); err != nil {
		t.Fatalf("Token before refresh window returned error: %v", err)
	}
	if got := endpoint.requests.Load(); got != 1 {
		t.Fatalf("expected the cached token to be reused before the refresh window, got %d requests", got)
	}

	now = now.Add(2 * time.Second)
	second, err := c.tokenSource.Token(ctx)
	if err != nil {
		t.Fatalf("second Token returned error: %v", err)
	}
	if got := endpoint.requests.Load(); got != 2 {
		t.Fatalf("expected 2 token requests after entering the refresh window, got %d", got)
	}
	if first.AccessToken == second.AccessToken {
		t.Fatalf("expected a new access token after refresh, got %q twice", first.AccessToken)
	}

	third, err := c.tokenSource.Token(ctx)
	if err != nil {
		t.Fatalf("third Token returned error: %v", err)
	}
	if got := endpoint.requests.Load(); got != 2 {
		t.Fatalf("expected the immediate third call to make no request, got %d requests", got)
	}
	if third.AccessToken != second.AccessToken {
		t.Fatalf("expected the third call to reuse %q, got %q", second.AccessToken, third.AccessToken)
	}
}

func TestAssertionLifetime(t *testing.T) {
	endpoint := newTokenEndpoint(t, 3600)
	c := newTokenTestClient(t, endpoint.server.URL)

	if _, err := c.tokenSource.Token(context.Background()); err != nil {
		t.Fatalf("Token returned error: %v", err)
	}

	endpoint.mu.Lock()
	defer endpoint.mu.Unlock()
	if len(endpoint.assertions) != 1 || endpoint.assertions[0] == "" {
		t.Fatalf("expected exactly one client_assertion, got %d", len(endpoint.assertions))
	}

	claims := jwt.MapClaims{}
	if _, _, err := jwt.NewParser().ParseUnverified(endpoint.assertions[0], claims); err != nil {
		t.Fatalf("failed to parse client_assertion: %v", err)
	}
	iat, err := claims.GetIssuedAt()
	if err != nil || iat == nil {
		t.Fatalf("client_assertion has no iat: %v", err)
	}
	exp, err := claims.GetExpirationTime()
	if err != nil || exp == nil {
		t.Fatalf("client_assertion has no exp: %v", err)
	}
	if got := exp.Unix() - iat.Unix(); got != 300 {
		t.Errorf("expected exp - iat == 300, got %d", got)
	}
	aud, err := claims.GetAudience()
	if err != nil {
		t.Fatalf("client_assertion has no aud: %v", err)
	}
	if len(aud) != 1 || aud[0] != "https://account.apple.com/auth/oauth2/v2/token" {
		t.Errorf("expected aud https://account.apple.com/auth/oauth2/v2/token, got %v", aud)
	}
}

func TestTokenRespectsContext(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	defer server.Close()
	defer close(release)

	c := newTokenTestClient(t, server.URL)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	time.AfterFunc(50*time.Millisecond, cancel)

	start := time.Now()
	_, err := c.tokenSource.Token(ctx)
	elapsed := time.Since(start)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if elapsed > time.Second {
		t.Fatalf("expected Token to return within 1s of cancellation, took %v", elapsed)
	}
}

func TestDoRequestSetsBearerToken(t *testing.T) {
	endpoint := newTokenEndpoint(t, 3600)

	var authHeaders []string
	var mu sync.Mutex
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		authHeaders = append(authHeaders, r.Header.Get("Authorization"))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[],"meta":{"paging":{"limit":100}}}`))
	}))
	defer api.Close()

	c := newTokenTestClient(t, endpoint.server.URL)
	c.baseURL = api.URL

	for range 2 {
		if _, err := c.GetApps(context.Background(), nil); err != nil {
			t.Fatalf("GetApps returned error: %v", err)
		}
	}

	mu.Lock()
	defer mu.Unlock()
	if len(authHeaders) != 2 || authHeaders[0] != "Bearer token-1" || authHeaders[1] != "Bearer token-1" {
		t.Fatalf("expected both API requests to carry %q, got %v", "Bearer token-1", authHeaders)
	}
	if got := endpoint.requests.Load(); got != 1 {
		t.Fatalf("expected one token request shared by both API calls, got %d", got)
	}
}

// newFakeTokenClient returns a client whose token endpoint is the fake's, with a 5 ms backoff base so retry tests don't wait the real 2 seconds.
func newFakeTokenClient(t *testing.T, s *fakeapple.Server, scope string) *Client {
	t.Helper()
	c, err := New(ClientOptions{
		BaseURL:     s.URL,
		TokenURL:    s.TokenURL,
		TeamID:      "BUSINESSAPI.fake-team",
		ClientID:    "BUSINESSAPI.fake-client",
		KeyID:       "fake-key",
		Scope:       scope,
		PrivateKey:  fakeapple.PrivateKeyPEM(t),
		backoffBase: 5 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}
	return c
}

func TestTokenRetriesOn429(t *testing.T) {
	s := fakeapple.New(t)
	s.ThrottleTokens(2, "")
	c := newFakeTokenClient(t, s, "business.api")

	tok, err := c.tokenSource.Token(context.Background())
	if err != nil {
		t.Fatalf("Token returned error: %v", err)
	}
	if tok.AccessToken == "" {
		t.Error("expected an access token")
	}
	if got := s.TokenRequests(); got != 3 {
		t.Errorf("expected 3 token requests (2 throttled, 1 success), got %d", got)
	}
}

func TestTokenHonorsRetryAfter(t *testing.T) {
	s := fakeapple.New(t)
	s.ThrottleTokens(1, "1")
	c := newFakeTokenClient(t, s, "business.api")

	start := time.Now()
	if _, err := c.tokenSource.Token(context.Background()); err != nil {
		t.Fatalf("Token returned error: %v", err)
	}
	if elapsed := time.Since(start); elapsed < time.Second {
		t.Errorf("expected Token to wait at least the 1s Retry-After, took %v", elapsed)
	}
	if got := s.TokenRequests(); got != 2 {
		t.Errorf("expected 2 token requests, got %d", got)
	}
}

func TestTokenGivesUpWithClearError(t *testing.T) {
	s := fakeapple.New(t)
	s.ThrottleTokens(10, "")
	c := newFakeTokenClient(t, s, "business.api")

	_, err := c.tokenSource.Token(context.Background())
	if err == nil {
		t.Fatal("expected an error once retries ran out")
	}
	const want = "Apple's token endpoint is rate limiting this API account (HTTP 429 Too many requests). The throttle can last more than an hour: wait, supply an unexpired token fetched earlier with AXM_ACCESS_TOKEN, or use another API account. Each provider process fetches its own token, so many Terraform runs in a short time can trigger this."
	if !strings.Contains(err.Error(), want) {
		t.Errorf("expected error to contain %q, got %q", want, err)
	}
	if got := s.TokenRequests(); got != 6 {
		t.Errorf("expected 6 token requests (1 + 5 retries), got %d", got)
	}
}

func TestTokenRespectsDeadlineDuring429(t *testing.T) {
	s := fakeapple.New(t)
	s.ThrottleTokens(10, "30")
	c := newFakeTokenClient(t, s, "business.api")

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err := c.tokenSource.Token(ctx)
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("expected Token to return within 1s, took %v", elapsed)
	}
	if err == nil {
		t.Fatal("expected an error")
	}
	if !errors.Is(err, context.DeadlineExceeded) && !strings.Contains(err.Error(), "rate limiting this API account") {
		t.Errorf("expected a context error or the rate-limit error, got %v", err)
	}
	if got := s.TokenRequests(); got != 1 {
		t.Errorf("expected the 30s Retry-After to stop retries after 1 request, got %d", got)
	}
}

func TestTokenNoRetryOn400(t *testing.T) {
	s := fakeapple.New(t)
	c := newFakeTokenClient(t, s, "bogus.scope")

	_, err := c.tokenSource.Token(context.Background())
	if err == nil {
		t.Fatal("expected the fake to reject the unknown scope")
	}
	if strings.Contains(err.Error(), "rate limiting") {
		t.Errorf("a 400 must not be reported as rate limiting: %v", err)
	}
	if got := s.TokenRequests(); got != 1 {
		t.Errorf("expected a non-429 error not to be retried, got %d token requests", got)
	}
}

func TestTokenRetriesAreSingleFlight(t *testing.T) {
	s := fakeapple.New(t)
	s.ThrottleTokens(2, "")
	c := newFakeTokenClient(t, s, "business.api")

	var wg sync.WaitGroup
	for range 5 {
		wg.Go(func() {
			if _, err := c.tokenSource.Token(context.Background()); err != nil {
				t.Errorf("Token returned error: %v", err)
			}
		})
	}
	wg.Wait()
	if got := s.TokenRequests(); got != 3 {
		t.Errorf("expected concurrent callers to share one retried fetch (3 requests), got %d", got)
	}
}
