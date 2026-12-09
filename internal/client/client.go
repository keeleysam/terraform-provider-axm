// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"strconv"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/time/rate"
)

const (
	maxRetries               = 5
	initialBackoff           = 2 * time.Second
	maxBackoff               = 30 * time.Second
	backoffJitter            = 0.2
	defaultRequestsPerSecond = 10
	rateLimiterBurst         = 10
)

var errRetryAfterPastDeadline = errors.New("server's Retry-After is past the operation's deadline")

// Logger is an interface for logging HTTP requests, responses, and authentication events
type Logger interface {
	LogRequest(ctx context.Context, method, url string, body []byte)
	LogResponse(ctx context.Context, statusCode int, headers http.Header, body []byte)
	LogAuth(ctx context.Context, message string, fields map[string]any)
}

// Client represents the Apple Device Management API client.
type Client struct {
	httpClient *http.Client
	// auth supplies the bearer token for every request: tokenSource itself, or a suppliedTokenSource when an access token was supplied.
	auth tokenProvider
	// tokenSource is the key based token source, nil when only an access token was supplied.
	tokenSource *appleTokenSource
	baseURL     string
	scope       string
	logger      Logger
	limiter     *rate.Limiter
	backoffBase time.Duration
}

// ErrorResponse represents the error details that an API returns in the response body whenever the API request isn’t successful.
type ErrorResponse struct {
	Errors []Error `json:"errors"`
}

// Error represents the details about an error that returns when an API request isn’t successful.
type Error struct {
	ID     string       `json:"id"`
	Status string       `json:"status"`
	Code   string       `json:"code"`
	Title  string       `json:"title"`
	Detail string       `json:"detail"`
	Source *ErrorSource `json:"source,omitzero"`
	Links  *ErrorLinks  `json:"links,omitzero"`
	Meta   any          `json:"meta,omitzero"`
}

// ErrorSource represents one of two possible types of values — source.Parameter when a query parameter produces the error, or source.JsonPointer when a problem with the entity produces the error.
type ErrorSource struct {
	Pointer   string `json:"pointer,omitempty"`
	Parameter string `json:"parameter,omitempty"`
}

// ErrorLinks provides links related to the error.
type ErrorLinks struct {
	About      string                `json:"about,omitempty"`
	Associated *ErrorLinksAssociated `json:"associated,omitzero"`
}

// ErrorLinksAssociated provides additional information about associated errors.
type ErrorLinksAssociated struct {
	Href string         `json:"href"`
	Meta map[string]any `json:"meta,omitempty"`
}

// PagedDocumentLinks represents links related to the response document, including paging links.
type PagedDocumentLinks struct {
	First string `json:"first,omitempty"`
	Next  string `json:"next,omitempty"`
	Self  string `json:"self"`
}

// RelationshipLinks represents links related to the response document, including self-links.
type RelationshipLinks struct {
	Include string `json:"include,omitempty"`
	Related string `json:"related,omitempty"`
	Self    string `json:"self,omitempty"`
}

// ResourceLinks represents self-links to requested resources.
type ResourceLinks struct {
	Self string `json:"self,omitempty"`
}

// DocumentLinks represents self-links to documents that can contain information for one or more resources.
type DocumentLinks struct {
	Self string `json:"self"`
}

// Meta represents metadata in a response.
type Meta struct {
	Paging Paging `json:"paging"`
}

// Paging represents paging details, such as the total number of resources and the per-page limit.
type Paging struct {
	Limit      int    `json:"limit"`
	NextCursor string `json:"nextCursor,omitempty"`
	Total      int    `json:"total,omitzero"`
}

// Data represents a generic data structure used in relationships.
type Data struct {
	ID   string `json:"id"`
	Type string `json:"type"`
}

/*
ClientOptions configures a Client. BaseURL and Scope are required, and so is either AccessToken or the key credentials (TeamID, ClientID, KeyID and PrivateKey). TokenURL defaults to Apple's token endpoint, RequestsPerSecond to 10 and HTTPClient to a client with a 30 second timeout. backoffBase overrides the 2 second initial retry backoff so tests can shrink it.

AccessToken is a token fetched earlier, used as the bearer token instead of requesting one. If Apple rejects it and the key credentials are complete, the client fetches its own token once and uses that from then on; without key credentials the rejection is returned as an error.
*/
type ClientOptions struct {
	BaseURL           string
	TokenURL          string
	AccessToken       string
	TeamID            string
	ClientID          string
	KeyID             string
	Scope             string
	PrivateKey        string
	RequestsPerSecond float64
	HTTPClient        *http.Client
	backoffBase       time.Duration
}

// New creates a Client from opts. Access tokens are fetched lazily on the first request and kept in memory only.
func New(opts ClientOptions) (*Client, error) {
	hc := opts.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}

	var tokenSource *appleTokenSource
	if opts.AccessToken == "" || hasKeyCredentials(opts) {
		var err error
		tokenSource, err = newAppleTokenSource(opts, hc)
		if err != nil {
			return nil, err
		}
	} else if opts.Scope == "" {
		return nil, errors.New("invalid config: scope is required")
	}

	var auth tokenProvider = tokenSource
	if opts.AccessToken != "" {
		auth = newSuppliedTokenSource(opts.AccessToken, tokenSource)
	}

	rps := opts.RequestsPerSecond
	if rps <= 0 {
		rps = defaultRequestsPerSecond
	}

	return &Client{
		httpClient:  hc,
		auth:        auth,
		tokenSource: tokenSource,
		baseURL:     opts.BaseURL,
		scope:       opts.Scope,
		limiter:     newRateLimiter(rps),
		backoffBase: opts.backoffBase,
	}, nil
}

// hasKeyCredentials reports whether opts has everything needed to sign client assertions and fetch tokens.
func hasKeyCredentials(opts ClientOptions) bool {
	return opts.TeamID != "" && opts.ClientID != "" && opts.KeyID != "" && opts.PrivateKey != ""
}

// newAppleTokenSource validates the key credentials in opts and returns a token source for them.
func newAppleTokenSource(opts ClientOptions, hc *http.Client) (*appleTokenSource, error) {
	config := &ClientConfig{
		TeamID:     opts.TeamID,
		ClientID:   opts.ClientID,
		KeyID:      opts.KeyID,
		Scope:      opts.Scope,
		PrivateKey: []byte(opts.PrivateKey),
	}
	if err := validateConfig(config); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}

	tokenURL := opts.TokenURL
	if tokenURL == "" {
		tokenURL = defaultTokenURL
	}
	tokenSource := newTokenSource(config, tokenURL, hc)
	tokenSource.backoffBase = opts.backoffBase
	return tokenSource, nil
}

// FetchAccessToken fetches one access token with the key credentials in opts, retrying while Apple's token endpoint rate limits the request, and returns it. opts.AccessToken, BaseURL and RequestsPerSecond are ignored. It is for tools that hand a token to later provider runs through AXM_ACCESS_TOKEN.
func FetchAccessToken(ctx context.Context, opts ClientOptions) (string, error) {
	hc := opts.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	tokenSource, err := newAppleTokenSource(opts, hc)
	if err != nil {
		return "", err
	}
	token, err := tokenSource.Token(ctx)
	if err != nil {
		return "", err
	}
	return token.AccessToken, nil
}

// newRateLimiter returns the limiter shared by every request from one Client. It starts with an empty bucket so the first burst of parallel Terraform operations is paced at rps rather than all sent at once; up to rateLimiterBurst requests can go out together after the client has been idle.
func newRateLimiter(rps float64) *rate.Limiter {
	l := rate.NewLimiter(rate.Limit(rps), rateLimiterBurst)
	l.AllowN(time.Now(), rateLimiterBurst)
	return l
}

// SetLogger sets the logger for the client.
func (c *Client) SetLogger(logger Logger) {
	c.logger = logger
	if c.auth != nil {
		c.auth.setLogger(logger)
	}
}

// Scope returns the configured OAuth scope for the client.
func (c *Client) Scope() string {
	return c.scope
}

// IsBusinessScope reports whether the client is configured for the business API scope.
func (c *Client) IsBusinessScope() bool {
	return c.scope == "business.api"
}

// TestAuth forces authentication and returns the access token's type and expiry. The token itself is never returned.
func (c *Client) TestAuth(ctx context.Context) (tokenType string, expiry time.Time, err error) {
	if c.auth == nil {
		return "", time.Time{}, errors.New("client has no credentials configured")
	}
	token, err := c.auth.Token(ctx)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("token failed: %w", err)
	}
	return token.TokenType, token.Expiry, nil
}

// isIdempotent reports whether a request with method can be sent again without risk of applying it twice.
func isIdempotent(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	}
	return false
}

// shouldRetry reports whether a response with status to a request with method is retried: idempotent methods on 429, 500, 502, 503 and 504, everything else (POST) only on 429.
func shouldRetry(method string, status int) bool {
	if status == http.StatusTooManyRequests {
		return true
	}
	if !isIdempotent(method) {
		return false
	}
	switch status {
	case http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	return false
}

// backoff returns the delay before retry number attempt (1-based): backoffBase doubling up to maxBackoff, with ±20% jitter.
func (c *Client) backoff(attempt int) time.Duration {
	return backoffDelay(c.backoffBase, attempt)
}

// backoffDelay is backoff for an explicit base, which falls back to initialBackoff when not positive. The token source shares it so token and API retries back off the same way.
func backoffDelay(base time.Duration, attempt int) time.Duration {
	if base <= 0 {
		base = initialBackoff
	}
	d := maxBackoff
	if shift := attempt - 1; shift < 16 {
		d = min(base<<shift, maxBackoff)
	}
	jitter := 1 - backoffJitter + 2*backoffJitter*rand.Float64()
	return time.Duration(float64(d) * jitter)
}

// retryDelay picks the wait before retrying resp. A parseable Retry-After on a 429 is honored as long as it ends before ctx's deadline, otherwise errRetryAfterPastDeadline is returned; everything else uses backoff.
func (c *Client) retryDelay(ctx context.Context, resp *http.Response, attempt int) (time.Duration, error) {
	retryAfter := ""
	if resp.StatusCode == http.StatusTooManyRequests {
		retryAfter = resp.Header.Get("Retry-After")
	}
	return retryWait(ctx, c.backoffBase, retryAfter, attempt)
}

// retryWait returns the wait before retry number attempt: the Retry-After header value when it parses, as long as it ends before ctx's deadline (otherwise errRetryAfterPastDeadline), else backoffDelay.
func retryWait(ctx context.Context, base time.Duration, retryAfter string, attempt int) (time.Duration, error) {
	if d, err := parseRetryAfter(retryAfter); err == nil {
		if deadline, ok := ctx.Deadline(); ok && time.Now().Add(d).After(deadline) {
			return 0, fmt.Errorf("%w: Retry-After of %v", errRetryAfterPastDeadline, d)
		}
		return d, nil
	}
	return backoffDelay(base, attempt), nil
}

// waitForRateLimit blocks until the shared limiter allows another request or ctx is done. When the limiter refuses because the wait would pass ctx's deadline, it returns a plain error while ctx.Err() is still nil; that is reported as context.DeadlineExceeded so callers can recognize a timeout with errors.Is.
func (c *Client) waitForRateLimit(ctx context.Context) error {
	if c.limiter == nil {
		return nil
	}
	err := c.limiter.Wait(ctx)
	if err == nil || ctx.Err() != nil {
		return err
	}
	if _, hasDeadline := ctx.Deadline(); hasDeadline {
		return fmt.Errorf("%w: %v", context.DeadlineExceeded, err)
	}
	return err
}

// bufferResponse reads and closes resp.Body, logs the response, and replaces the body with an in-memory copy so callers can still read it.
func (c *Client) bufferResponse(ctx context.Context, resp *http.Response) error {
	if resp.Body == nil {
		return nil
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		return fmt.Errorf("failed to read response body: %w", err)
	}
	if c.logger != nil {
		c.logger.LogResponse(ctx, resp.StatusCode, resp.Header, body)
	}
	resp.Body = io.NopCloser(bytes.NewReader(body))
	return nil
}

/*
doRequest sends req with a bearer token from the token source, waiting on the shared rate limiter before every attempt.

Idempotent methods are retried on 429, 500, 502, 503, 504 and transport errors, POST only on 429, up to maxRetries times with the delay from retryDelay. Once retries run out, or a Retry-After would pass ctx's deadline, the last response is returned as an error wrapping its *APIError.

A 401 drops the cached token and the request is sent once more with a fresh one; a second 401 is returned to the caller like any other response. With a supplied access token, the first 401 switches to the key credentials, or fails with errSuppliedTokenRejected when there are none.

Rate limiting and retries live here rather than in the HTTP transport so the token request, which shares the *http.Client, is not throttled or retried by API policy.
*/
func (c *Client) doRequest(ctx context.Context, req *http.Request) (*http.Response, error) {
	var requestBody []byte
	if req.Body != nil {
		var err error
		requestBody, err = io.ReadAll(req.Body)
		if err != nil {
			return nil, fmt.Errorf("failed to read request body: %w", err)
		}
		_ = req.Body.Close()
	}

	retries := 0
	refreshedToken := false

	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := c.waitForRateLimit(ctx); err != nil {
			return nil, err
		}

		if requestBody != nil {
			req.Body = io.NopCloser(bytes.NewReader(requestBody))
			req.ContentLength = int64(len(requestBody))
		}

		if c.logger != nil {
			c.logger.LogRequest(ctx, req.Method, req.URL.String(), requestBody)
		}

		var token *oauth2.Token
		if c.auth != nil {
			var err error
			token, err = c.auth.Token(ctx)
			if err != nil {
				return nil, fmt.Errorf("authentication failed: %w", err)
			}
			req.Header.Set("Authorization", "Bearer "+token.AccessToken)
		}

		resp, err := c.httpClient.Do(req)
		if err != nil {
			if ctx.Err() != nil || !isIdempotent(req.Method) || retries >= maxRetries {
				return nil, err
			}
			retries++
			delay := c.backoff(retries)
			c.logRetry(ctx, map[string]any{"error": "transport error", "delay_secs": delay.Seconds(), "attempt": retries})
			if err := waitWithContext(ctx, delay); err != nil {
				return nil, err
			}
			continue
		}

		if resp.StatusCode == http.StatusUnauthorized && token != nil && !refreshedToken {
			if err := c.bufferResponse(ctx, resp); err != nil {
				return nil, err
			}
			c.auth.invalidate(token)
			refreshedToken = true
			if c.logger != nil {
				c.logger.LogAuth(ctx, "Access token rejected, retrying once with a new token", nil)
			}
			continue
		}

		if !shouldRetry(req.Method, resp.StatusCode) {
			if c.logger != nil {
				if err := c.bufferResponse(ctx, resp); err != nil {
					return nil, err
				}
			}
			return resp, nil
		}

		if err := c.bufferResponse(ctx, resp); err != nil {
			return nil, err
		}

		if retries >= maxRetries {
			return nil, fmt.Errorf("giving up after %d retries: %w", retries, c.handleErrorResponse(resp))
		}

		delay, err := c.retryDelay(ctx, resp, retries+1)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", err, c.handleErrorResponse(resp))
		}
		retries++
		c.logRetry(ctx, map[string]any{"status_code": resp.StatusCode, "delay_secs": delay.Seconds(), "attempt": retries})
		if err := waitWithContext(ctx, delay); err != nil {
			return nil, err
		}
	}
}

func (c *Client) logRetry(ctx context.Context, fields map[string]any) {
	if c.logger != nil {
		c.logger.LogAuth(ctx, "Retrying after transient error", fields)
	}
}

func parseRetryAfter(header string) (time.Duration, error) {
	if header == "" {
		return 0, errors.New("missing Retry-After header")
	}

	if seconds, err := strconv.Atoi(header); err == nil {
		return time.Duration(seconds) * time.Second, nil
	}

	if retryTime, err := http.ParseTime(header); err == nil {
		delay := time.Until(retryTime)
		if delay <= 0 {
			return 0, errors.New("Retry-After time already elapsed")
		}
		return delay, nil
	}

	return 0, fmt.Errorf("invalid Retry-After header: %s", header)
}

func waitWithContext(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}

	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
