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
)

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

// fetchToken signs a new client assertion and exchanges it for an access token. The caller must hold s.mu.
func (s *appleTokenSource) fetchToken(ctx context.Context) (*oauth2.Token, error) {
	if s.logger != nil {
		s.logger.LogAuth(ctx, "Requesting new access token", nil)
	}

	assertion, err := s.createClientAssertion()
	if err != nil {
		return nil, fmt.Errorf("failed to create client assertion: %w", err)
	}

	data := url.Values{}
	data.Set("grant_type", "client_credentials")
	data.Set("client_id", s.config.ClientID)
	data.Set("client_assertion_type", "urn:ietf:params:oauth:client-assertion-type:jwt-bearer")
	data.Set("client_assertion", assertion)
	data.Set("scope", s.config.Scope)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.tokenURL, strings.NewReader(data.Encode()))
	if err != nil {
		return nil, fmt.Errorf("failed to create token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("token request failed: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		var apiErr AuthErrorResponse
		if err := json.UnmarshalRead(resp.Body, &apiErr); err != nil {
			return nil, fmt.Errorf("token request failed with status %d", resp.StatusCode)
		}
		return nil, fmt.Errorf("token request failed: %s - %s", apiErr.Error, apiErr.ErrorDescription)
	}

	var tokenResp TokenResponse
	if err := json.UnmarshalRead(resp.Body, &tokenResp); err != nil {
		return nil, fmt.Errorf("failed to parse token response: %w", err)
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

	return token, nil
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
