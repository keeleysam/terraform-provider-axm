// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// bearerAPI is an httptest API that answers 200 for any bearer token except rejected, which gets Apple's 401, and records the Authorization headers it saw.
type bearerAPI struct {
	server *httptest.Server
	mu     sync.Mutex
	auth   []string
}

func newBearerAPI(t *testing.T, rejected string) *bearerAPI {
	t.Helper()
	a := &bearerAPI{}
	a.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := r.Header.Get("Authorization")
		a.mu.Lock()
		a.auth = append(a.auth, header)
		a.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if rejected == "*" || header == "Bearer "+rejected {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"errors":[{"status":"401","code":"NOT_AUTHORIZED","title":"Unauthorized","detail":"token expired"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":[],"meta":{"paging":{"limit":1000}}}`))
	}))
	t.Cleanup(a.server.Close)
	return a
}

func (a *bearerAPI) headers() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.auth...)
}

func newSuppliedTokenClient(t *testing.T, apiURL, tokenURL, accessToken string, withKey bool) *Client {
	t.Helper()
	opts := ClientOptions{
		BaseURL:           apiURL,
		TokenURL:          tokenURL,
		AccessToken:       accessToken,
		Scope:             "business.api",
		RequestsPerSecond: 1000,
		backoffBase:       time.Millisecond,
	}
	if withKey {
		opts.TeamID = "TEAM123"
		opts.ClientID = "CLIENT456"
		opts.KeyID = "KEY789"
		opts.PrivateKey = string(generateTestP8Key(t))
	}
	c, err := New(opts)
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}
	return c
}

func TestSuppliedTokenUsedWithoutTokenRequest(t *testing.T) {
	for _, withKey := range []bool{false, true} {
		t.Run(map[bool]string{false: "token_only", true: "with_key"}[withKey], func(t *testing.T) {
			api := newBearerAPI(t, "")
			endpoint := newTokenEndpoint(t, 3600)
			c := newSuppliedTokenClient(t, api.server.URL, endpoint.server.URL, "supplied", withKey)

			for range 2 {
				if _, err := c.GetApps(context.Background(), nil); err != nil {
					t.Fatalf("GetApps returned error: %v", err)
				}
			}
			if got := endpoint.requests.Load(); got != 0 {
				t.Errorf("token endpoint hit %d times, want 0", got)
			}
			if got := api.headers(); len(got) != 2 || got[0] != "Bearer supplied" || got[1] != "Bearer supplied" {
				t.Errorf("Authorization headers = %v, want the supplied token twice", got)
			}
		})
	}
}

func TestSuppliedTokenRejectedFallsBackToKeyOnce(t *testing.T) {
	api := newBearerAPI(t, "supplied")
	endpoint := newTokenEndpoint(t, 3600)
	c := newSuppliedTokenClient(t, api.server.URL, endpoint.server.URL, "supplied", true)

	for range 2 {
		if _, err := c.GetApps(context.Background(), nil); err != nil {
			t.Fatalf("GetApps returned error: %v", err)
		}
	}
	if got := endpoint.requests.Load(); got != 1 {
		t.Errorf("token endpoint hit %d times, want 1", got)
	}
	want := []string{"Bearer supplied", "Bearer token-1", "Bearer token-1"}
	if got := api.headers(); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("Authorization headers = %v, want %v", got, want)
	}
}

func TestSuppliedTokenRejectedConcurrentlyFetchesOnce(t *testing.T) {
	api := newBearerAPI(t, "supplied")
	endpoint := newTokenEndpoint(t, 3600)
	c := newSuppliedTokenClient(t, api.server.URL, endpoint.server.URL, "supplied", true)

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if _, err := c.GetApps(context.Background(), nil); err != nil {
				t.Errorf("GetApps returned error: %v", err)
			}
		})
	}
	wg.Wait()
	if got := endpoint.requests.Load(); got != 1 {
		t.Errorf("token endpoint hit %d times, want 1", got)
	}
}

func TestSuppliedTokenRejectedWithoutKey(t *testing.T) {
	api := newBearerAPI(t, "*")
	endpoint := newTokenEndpoint(t, 3600)
	c := newSuppliedTokenClient(t, api.server.URL, endpoint.server.URL, "supplied", false)

	const want = "The supplied access token (access_token / AXM_ACCESS_TOKEN) was rejected by Apple; it may have expired (tokens last one hour). Supply a fresh token or configure client_id, key_id and private_key."
	for range 2 {
		_, err := c.GetApps(context.Background(), nil)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("err = %v, want it to contain %q", err, want)
		}
	}
	if got := len(api.headers()); got != 1 {
		t.Errorf("API hit %d times, want 1 (a rejected token is not sent again)", got)
	}
	if got := endpoint.requests.Load(); got != 0 {
		t.Errorf("token endpoint hit %d times, want 0", got)
	}
}

func TestNewRequiresTokenOrKey(t *testing.T) {
	_, err := New(ClientOptions{BaseURL: "https://api-business.apple.com", Scope: "business.api"})
	if err == nil {
		t.Fatal("New with neither an access token nor key credentials returned no error")
	}
	if !strings.Contains(err.Error(), "client_id") {
		t.Errorf("err = %v, want it to name client_id", err)
	}
}

func TestFetchAccessToken(t *testing.T) {
	endpoint := newTokenEndpoint(t, 3600)
	tok, err := FetchAccessToken(context.Background(), ClientOptions{
		TokenURL:   endpoint.server.URL,
		TeamID:     "TEAM123",
		ClientID:   "CLIENT456",
		KeyID:      "KEY789",
		Scope:      "business.api",
		PrivateKey: string(generateTestP8Key(t)),
	})
	if err != nil {
		t.Fatalf("FetchAccessToken returned error: %v", err)
	}
	if tok != "token-1" {
		t.Errorf("token = %q, want token-1", tok)
	}
	if got := endpoint.requests.Load(); got != 1 {
		t.Errorf("token endpoint hit %d times, want 1", got)
	}
}
