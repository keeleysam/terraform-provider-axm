// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// newPolicyTestClient builds a Client through New against a local token endpoint, with a tiny backoff base so retry tests run fast.
func newPolicyTestClient(t *testing.T, apiURL string, rps float64, hc *http.Client) (*Client, *tokenEndpoint) {
	t.Helper()
	endpoint := newTokenEndpoint(t, 3600)
	c, err := New(ClientOptions{
		BaseURL:           apiURL,
		TokenURL:          endpoint.server.URL,
		TeamID:            "TEAM123",
		ClientID:          "CLIENT456",
		KeyID:             "KEY789",
		Scope:             "business.api",
		PrivateKey:        string(generateTestP8Key(t)),
		RequestsPerSecond: rps,
		HTTPClient:        hc,
		backoffBase:       10 * time.Millisecond,
	})
	if err != nil {
		t.Fatalf("New returned error: %v", err)
	}
	return c, endpoint
}

type scriptedResponse struct {
	status     int
	retryAfter string
	netErr     bool
}

// failAPIOnceTransport fails the first request to an API path with a transport error, leaving token requests alone.
type failAPIOnceTransport struct {
	base   http.RoundTripper
	failed atomic.Bool
}

func (f *failAPIOnceTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if strings.HasPrefix(req.URL.Path, "/v1/") && f.failed.CompareAndSwap(false, true) {
		return nil, errors.New("simulated connection reset")
	}
	return f.base.RoundTrip(req)
}

func TestRetryPolicy(t *testing.T) {
	tests := []struct {
		name         string
		method       string
		script       []scriptedResponse
		wantRequests int32
		wantStatus   int
		wantErrCode  int
		minElapsed   time.Duration
	}{
		{
			name:         "get_500_then_200",
			method:       http.MethodGet,
			script:       []scriptedResponse{{status: 500}, {status: 200}},
			wantRequests: 2,
			wantStatus:   200,
		},
		{
			name:         "get_network_error_then_200",
			method:       http.MethodGet,
			script:       []scriptedResponse{{netErr: true}, {status: 200}},
			wantRequests: 1,
			wantStatus:   200,
		},
		{
			name:         "post_503_not_retried",
			method:       http.MethodPost,
			script:       []scriptedResponse{{status: 503}, {status: 201}},
			wantRequests: 1,
			wantErrCode:  503,
		},
		{
			name:         "post_429_retry_after_then_201",
			method:       http.MethodPost,
			script:       []scriptedResponse{{status: 429, retryAfter: "1"}, {status: 201}},
			wantRequests: 2,
			wantStatus:   201,
			minElapsed:   900 * time.Millisecond,
		},
		{
			name:         "get_429_without_retry_after_backs_off",
			method:       http.MethodGet,
			script:       []scriptedResponse{{status: 429}, {status: 200}},
			wantRequests: 2,
			wantStatus:   200,
			minElapsed:   8 * time.Millisecond,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var served atomic.Int32
			var step atomic.Int32
			api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				served.Add(1)
				i := int(step.Add(1)) - 1
				for i < len(tt.script) && tt.script[i].netErr {
					i = int(step.Add(1)) - 1
				}
				if i >= len(tt.script) {
					t.Errorf("unexpected request %d", i+1)
					w.WriteHeader(http.StatusTeapot)
					return
				}
				resp := tt.script[i]
				if resp.retryAfter != "" {
					w.Header().Set("Retry-After", resp.retryAfter)
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(resp.status)
				if resp.status >= 400 {
					_, _ = w.Write([]byte(`{"errors":[{"status":"` + http.StatusText(resp.status) + `","code":"ERR","title":"Error","detail":"scripted"}]}`))
					return
				}
				_, _ = w.Write([]byte(`{}`))
			}))
			defer api.Close()

			hc := &http.Client{}
			if tt.script[0].netErr {
				hc.Transport = &failAPIOnceTransport{base: http.DefaultTransport}
			}
			c, _ := newPolicyTestClient(t, api.URL, 1000, hc)

			req, err := http.NewRequestWithContext(context.Background(), tt.method, api.URL+"/v1/thing", strings.NewReader(`{"a":1}`))
			if err != nil {
				t.Fatal(err)
			}
			start := time.Now()
			resp, err := c.doRequest(context.Background(), req)
			elapsed := time.Since(start)

			if tt.wantErrCode != 0 {
				if err == nil {
					defer func() { _ = resp.Body.Close() }()
					if resp.StatusCode != tt.wantErrCode {
						t.Fatalf("status = %d, want %d", resp.StatusCode, tt.wantErrCode)
					}
				} else {
					var apiErr *APIError
					if !errors.As(err, &apiErr) || apiErr.StatusCode != tt.wantErrCode {
						t.Fatalf("err = %v, want APIError %d", err, tt.wantErrCode)
					}
				}
			} else {
				if err != nil {
					t.Fatalf("doRequest returned error: %v", err)
				}
				defer func() { _ = resp.Body.Close() }()
				if resp.StatusCode != tt.wantStatus {
					t.Fatalf("status = %d, want %d", resp.StatusCode, tt.wantStatus)
				}
			}
			if got := served.Load(); got != tt.wantRequests {
				t.Errorf("server saw %d requests, want %d", got, tt.wantRequests)
			}
			if elapsed < tt.minElapsed {
				t.Errorf("elapsed %v, want at least %v", elapsed, tt.minElapsed)
			}
		})
	}
}

func TestRetryGivesUpAfterMaxRetries(t *testing.T) {
	var served atomic.Int32
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		served.Add(1)
		w.Header().Set("Retry-After", "0")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer api.Close()

	c, _ := newPolicyTestClient(t, api.URL, 1000, nil)
	req, _ := http.NewRequest(http.MethodGet, api.URL+"/v1/thing", nil)
	_, err := c.doRequest(context.Background(), req)

	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("err = %v, want APIError 429", err)
	}
	if got := served.Load(); got != maxRetries+1 {
		t.Fatalf("server saw %d requests, want %d", got, maxRetries+1)
	}
}

func TestRetryAfterBeyondDeadlineFailsFast(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "120")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer api.Close()

	c, _ := newPolicyTestClient(t, api.URL, 1000, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, api.URL+"/v1/thing", nil)

	start := time.Now()
	_, err := c.doRequest(ctx, req)
	if err == nil {
		t.Fatal("expected an error")
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("doRequest waited %v instead of failing fast", time.Since(start))
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("err = %v, want a wrapped APIError 429", err)
	}
}

func TestRateLimiterShared(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer api.Close()

	c, _ := newPolicyTestClient(t, api.URL, 5, nil)
	if _, err := c.tokenSource.Token(context.Background()); err != nil {
		t.Fatalf("Token returned error: %v", err)
	}

	start := time.Now()
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			req, _ := http.NewRequest(http.MethodGet, api.URL+"/v1/thing", nil)
			resp, err := c.doRequest(context.Background(), req)
			if err != nil {
				t.Errorf("doRequest returned error: %v", err)
				return
			}
			_ = resp.Body.Close()
		})
	}
	wg.Wait()

	if elapsed := time.Since(start); elapsed < 1600*time.Millisecond {
		t.Fatalf("10 concurrent GETs at 5 rps took %v, want at least 1.6s", elapsed)
	}
}

func TestDoRequest401RefreshesTokenOnce(t *testing.T) {
	t.Run("second_attempt_succeeds", func(t *testing.T) {
		var mu sync.Mutex
		var auth []string
		api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			auth = append(auth, r.Header.Get("Authorization"))
			n := len(auth)
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			if n == 1 {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"errors":[{"status":"401","code":"NOT_AUTHORIZED","title":"Unauthorized","detail":"token expired"}]}`))
				return
			}
			_, _ = w.Write([]byte(`{"data":[],"meta":{"paging":{"limit":1000}}}`))
		}))
		defer api.Close()

		c, endpoint := newPolicyTestClient(t, api.URL, 1000, nil)
		if _, err := c.GetApps(context.Background(), nil); err != nil {
			t.Fatalf("GetApps returned error: %v", err)
		}
		if got := endpoint.requests.Load(); got != 2 {
			t.Fatalf("token endpoint hit %d times, want 2", got)
		}
		mu.Lock()
		defer mu.Unlock()
		if len(auth) != 2 || auth[0] != "Bearer token-1" || auth[1] != "Bearer token-2" {
			t.Fatalf("Authorization headers = %v, want [Bearer token-1 Bearer token-2]", auth)
		}
	})

	t.Run("second_401_returns_api_error", func(t *testing.T) {
		var served atomic.Int32
		api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			served.Add(1)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"errors":[{"status":"401","code":"NOT_AUTHORIZED","title":"Unauthorized","detail":"bad credentials"}]}`))
		}))
		defer api.Close()

		c, endpoint := newPolicyTestClient(t, api.URL, 1000, nil)
		_, err := c.GetApps(context.Background(), nil)

		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusUnauthorized {
			t.Fatalf("err = %v, want APIError 401", err)
		}
		if got := served.Load(); got != 2 {
			t.Errorf("API hit %d times, want 2", got)
		}
		if got := endpoint.requests.Load(); got != 2 {
			t.Errorf("token endpoint hit %d times, want 2", got)
		}
	})
}
