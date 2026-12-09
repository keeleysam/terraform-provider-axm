// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"
	"crypto/rand"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/oauth2"
)

const (
	defaultTokenURL    = "https://account.apple.com/auth/oauth2/token"
	audienceURL        = "https://account.apple.com/auth/oauth2/v2/token"
	assertionLifetime  = 5 * time.Minute
	tokenRefreshBuffer = 5 * time.Minute

	// maxTokenRetries is how many times a 429 from the token endpoint is retried, so a fetch makes at most 1 + maxTokenRetries requests.
	maxTokenRetries = 5
	// tokenRetryCeiling bounds the total time of one token fetch, retries and waits included, when the caller's context has no deadline of its own.
	tokenRetryCeiling = 5 * time.Minute
)

// errTokenRateLimited is returned once a token fetch has given up on a rate limited token endpoint.
var errTokenRateLimited = errors.New("Apple's token endpoint is rate limiting this API account (HTTP 429 Too many requests). The throttle can last more than an hour: wait, supply an unexpired token fetched earlier with AXM_ACCESS_TOKEN, or use another API account. Each provider process fetches its own token, so many Terraform runs in a short time can trigger this.")

// errSuppliedTokenRejected is returned once Apple has rejected a supplied access token and there are no key credentials to fetch a new one with.
var errSuppliedTokenRejected = errors.New("The supplied access token (access_token / AXM_ACCESS_TOKEN) was rejected by Apple; it may have expired (tokens last one hour). Supply a fresh token or configure client_id, key_id and private_key.")

// tokenProvider hands out the bearer token for API requests. invalidate is called with the token Apple rejected with a 401, so the next Token call can return a different one.
type tokenProvider interface {
	Token(ctx context.Context) (*oauth2.Token, error)
	invalidate(stale *oauth2.Token)
	setLogger(logger Logger)
}

// ClientConfig holds the credentials and settings required to authenticate with the Apple API.
type ClientConfig struct {
	ClientID   string
	TeamID     string
	KeyID      string
	PrivateKey []byte
	Scope      string
}

// TokenResponse represents the JSON response from Apple's OAuth token endpoint.
type TokenResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int    `json:"expires_in"`
	Scope       string `json:"scope"`
}

// AuthErrorResponse represents an error response from Apple's OAuth token endpoint.
type AuthErrorResponse struct {
	Error            string `json:"error"`
	ErrorDescription string `json:"error_description,omitempty"`
	ErrorURI         string `json:"error_uri,omitempty"`
}

/*
appleTokenSource exchanges short-lived JWT client assertions for access tokens at Apple's OAuth endpoint.

The current token is held in memory only, under mu, and is refreshed once it is within tokenRefreshBuffer of expiry. Nothing is written to disk. A fresh assertion is signed for every token request, since it is only used for that one exchange.
*/
type appleTokenSource struct {
	config     *ClientConfig
	tokenURL   string
	httpClient *http.Client
	logger     Logger
	now        func() time.Time

	// backoffBase is the initial token retry backoff, shared with the API retries; zero means initialBackoff.
	backoffBase time.Duration

	mu    sync.Mutex
	token *oauth2.Token
}

func newTokenSource(config *ClientConfig, tokenURL string, httpClient *http.Client) *appleTokenSource {
	return &appleTokenSource{
		config:     config,
		tokenURL:   tokenURL,
		httpClient: httpClient,
	}
}

func (s *appleTokenSource) setLogger(logger Logger) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.logger = logger
}

func (s *appleTokenSource) clock() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

// Token returns the cached access token, fetching a new one with ctx when none is held or the held one is within tokenRefreshBuffer of expiry.
func (s *appleTokenSource) Token(ctx context.Context) (*oauth2.Token, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.token != nil && s.clock().Before(s.token.Expiry.Add(-tokenRefreshBuffer)) {
		return s.token, nil
	}

	token, err := s.fetchToken(ctx)
	if err != nil {
		return nil, err
	}
	s.token = token
	return token, nil
}

// invalidate drops the cached token if it is still stale, so the next Token call fetches a new one. Comparing against the token the caller used means concurrent 401s for the same token cause only one refresh.
func (s *appleTokenSource) invalidate(stale *oauth2.Token) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.token == stale {
		s.token = nil
	}
}

/*
suppliedTokenSource returns an access token supplied by the user (access_token / AXM_ACCESS_TOKEN) without making any token request.

Once Apple rejects the supplied token it is never sent again: Token then delegates to fallback, the key based token source, or returns errSuppliedTokenRejected when there are no key credentials. The switch happens once; later 401s are handled by fallback like any key based client. Its expiry is unknown, so the token's Expiry is zero.
*/
type suppliedTokenSource struct {
	supplied *oauth2.Token
	fallback *appleTokenSource

	mu       sync.Mutex
	rejected bool
}

func newSuppliedTokenSource(accessToken string, fallback *appleTokenSource) *suppliedTokenSource {
	return &suppliedTokenSource{
		supplied: &oauth2.Token{AccessToken: accessToken, TokenType: "Bearer"},
		fallback: fallback,
	}
}

func (s *suppliedTokenSource) setLogger(logger Logger) {
	if s.fallback != nil {
		s.fallback.setLogger(logger)
	}
}

func (s *suppliedTokenSource) Token(ctx context.Context) (*oauth2.Token, error) {
	s.mu.Lock()
	rejected := s.rejected
	s.mu.Unlock()

	if !rejected {
		return s.supplied, nil
	}
	if s.fallback == nil {
		return nil, errSuppliedTokenRejected
	}
	return s.fallback.Token(ctx)
}

func (s *suppliedTokenSource) invalidate(stale *oauth2.Token) {
	if stale != s.supplied {
		if s.fallback != nil {
			s.fallback.invalidate(stale)
		}
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.rejected = true
}

/*
fetchToken exchanges a freshly signed client assertion for an access token, retrying while the token endpoint answers 429. The caller must hold s.mu, so concurrent callers share one fetch and never send token requests in parallel.

Apple rate limits the token endpoint per API account (about 20 tokens in 5 minutes), so only 429 is retried: up to maxTokenRetries times with the backoff the API retries use, honoring Retry-After. Retrying stops early when the next wait would pass ctx's deadline, and a ctx without a deadline gets tokenRetryCeiling. Token requests deliberately bypass the API rate limiter.
*/
func (s *appleTokenSource) fetchToken(ctx context.Context) (*oauth2.Token, error) {
	if s.logger != nil {
		s.logger.LogAuth(ctx, "Requesting new access token", nil)
	}

	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, tokenRetryCeiling)
		defer cancel()
	}

	for attempt := 0; ; attempt++ {
		token, retryAfter, err := s.requestToken(ctx)
		if !errors.Is(err, errTokenRateLimited) {
			return token, err
		}
		if attempt >= maxTokenRetries {
			return nil, err
		}

		delay, waitErr := retryWait(ctx, s.backoffBase, retryAfter, attempt+1)
		if waitErr != nil {
			return nil, err
		}
		if s.logger != nil {
			s.logger.LogAuth(ctx, "Token endpoint rate limited the request, retrying", map[string]any{
				"delay_secs": delay.Seconds(),
				"attempt":    attempt + 1,
			})
		}
		if waitErr := waitWithContext(ctx, delay); waitErr != nil {
			return nil, fmt.Errorf("%w (while waiting to retry: %w)", err, waitErr)
		}
	}
}

// requestToken makes one token request with a new client assertion. A 429 returns errTokenRateLimited and the response's Retry-After header value.
func (s *appleTokenSource) requestToken(ctx context.Context) (*oauth2.Token, string, error) {
	assertion, err := s.createClientAssertion()
	if err != nil {
		return nil, "", fmt.Errorf("failed to create client assertion: %w", err)
	}

	data := url.Values{}
	data.Set("grant_type", "client_credentials")
	data.Set("client_id", s.config.ClientID)
	data.Set("client_assertion_type", "urn:ietf:params:oauth:client-assertion-type:jwt-bearer")
	data.Set("client_assertion", assertion)
	data.Set("scope", s.config.Scope)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.tokenURL, strings.NewReader(data.Encode()))
	if err != nil {
		return nil, "", fmt.Errorf("failed to create token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("token request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, resp.Header.Get("Retry-After"), errTokenRateLimited
	}

	if resp.StatusCode != http.StatusOK {
		var apiErr AuthErrorResponse
		if err := json.UnmarshalRead(resp.Body, &apiErr); err != nil {
			return nil, "", fmt.Errorf("token request failed with status %d", resp.StatusCode)
		}
		return nil, "", fmt.Errorf("token request failed: %s - %s", apiErr.Error, apiErr.ErrorDescription)
	}

	var tokenResp TokenResponse
	if err := json.UnmarshalRead(resp.Body, &tokenResp); err != nil {
		return nil, "", fmt.Errorf("failed to parse token response: %w", err)
	}

	token := &oauth2.Token{
		AccessToken: tokenResp.AccessToken,
		TokenType:   tokenResp.TokenType,
		Expiry:      s.clock().Add(time.Duration(tokenResp.ExpiresIn) * time.Second),
	}

	if s.logger != nil {
		s.logger.LogAuth(ctx, "Successfully obtained new access token", map[string]any{
			"expires_at": token.Expiry,
		})
	}

	return token, "", nil
}

// createClientAssertion generates a signed JWT client assertion for Apple's OAuth endpoint, valid for assertionLifetime.
func (s *appleTokenSource) createClientAssertion() (string, error) {
	now := s.clock()

	claims := jwt.RegisteredClaims{
		Issuer:    s.config.TeamID,
		Subject:   s.config.ClientID,
		Audience:  jwt.ClaimStrings{audienceURL},
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(assertionLifetime)),
		ID:        newUUIDv4(),
	}

	token := jwt.NewWithClaims(jwt.SigningMethodES256, claims)
	token.Header["kid"] = s.config.KeyID

	key, err := jwt.ParseECPrivateKeyFromPEM(s.config.PrivateKey)
	if err != nil {
		return "", fmt.Errorf("failed to parse private key: %w", err)
	}

	signedToken, err := token.SignedString(key)
	if err != nil {
		return "", fmt.Errorf("failed to sign token: %w", err)
	}

	return signedToken, nil
}

// newUUIDv4 generates a random UUID v4 string using crypto/rand.
func newUUIDv4() string {
	var uuid [16]byte
	_, _ = rand.Read(uuid[:])
	uuid[6] = (uuid[6] & 0x0f) | 0x40
	uuid[8] = (uuid[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", uuid[0:4], uuid[4:6], uuid[6:8], uuid[8:10], uuid[10:16])
}

// validateConfig checks that all required fields are present in the client configuration.
func validateConfig(config *ClientConfig) error {
	if config.ClientID == "" {
		return errors.New("client_id is required")
	}
	if config.TeamID == "" {
		return errors.New("team_id is required")
	}
	if config.KeyID == "" {
		return errors.New("key_id is required")
	}
	if len(config.PrivateKey) == 0 {
		return errors.New("private_key is required")
	}
	if config.Scope == "" {
		return errors.New("scope is required")
	}
	return nil
}
