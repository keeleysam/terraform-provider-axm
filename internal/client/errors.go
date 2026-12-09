// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"
)

const errorSnippetLength = 200

// APIError is returned for every non-2xx response from the Apple API. Code, Title, Detail and RequestID come from the first JSON:API error object; when the body is not JSON:API, Detail holds a snippet of the body instead.
type APIError struct {
	StatusCode int
	Code       string
	Title      string
	Detail     string
	RequestID  string
}

// Error formats the error as "title: detail (HTTP status, code CODE, request ID ID)", leaving out the parts Apple did not send.
func (e *APIError) Error() string {
	var msg string
	switch {
	case e.Title != "" && e.Detail != "":
		msg = e.Title + ": " + e.Detail
	case e.Title != "":
		msg = e.Title
	case e.Detail != "":
		msg = e.Detail
	default:
		msg = "unknown error occurred"
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s (HTTP %d", msg, e.StatusCode)
	if e.Code != "" {
		fmt.Fprintf(&b, ", code %s", e.Code)
	}
	if e.RequestID != "" {
		fmt.Fprintf(&b, ", request ID %s", e.RequestID)
	}
	b.WriteString(")")
	return b.String()
}

// IsNotFound reports whether err is, or wraps, an APIError for HTTP 404.
func IsNotFound(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound
}

// IsConflict reports whether err is, or wraps, an APIError for HTTP 409.
func IsConflict(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusConflict
}

// handleErrorResponse reads a non-2xx response body into an *APIError. The caller still owns and closes resp.Body.
func (c *Client) handleErrorResponse(resp *http.Response) error {
	apiErr := &APIError{StatusCode: resp.StatusCode}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		apiErr.Detail = fmt.Sprintf("failed to read error response body: %v", err)
		return apiErr
	}

	var errResp ErrorResponse
	if err := json.Unmarshal(body, &errResp); err == nil && len(errResp.Errors) > 0 {
		e := errResp.Errors[0]
		apiErr.Code = e.Code
		apiErr.Title = e.Title
		apiErr.Detail = e.Detail
		apiErr.RequestID = e.ID
	} else {
		snippet := strings.TrimSpace(string(body))
		if len(snippet) > errorSnippetLength {
			// Cut on a UTF-8 boundary so a multibyte character is never split.
			cut := errorSnippetLength
			for cut > 0 && !utf8.RuneStart(snippet[cut]) {
				cut--
			}
			snippet = snippet[:cut] + "..."
		}
		apiErr.Detail = snippet
	}

	if apiErr.RequestID == "" {
		apiErr.RequestID = resp.Header.Get("X-Request-Id")
	}
	return apiErr
}
