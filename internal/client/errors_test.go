// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"unicode/utf8"
)

func newErrorResponse(status int, contentType, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{contentType}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestHandleErrorResponseTyped(t *testing.T) {
	c := &Client{}

	t.Run("json_api_404", func(t *testing.T) {
		body := `{"errors":[{"id":"req-1","status":"404","code":"NOT_FOUND","title":"Not Found","detail":"The blueprint was not found"}]}`
		err := c.handleErrorResponse(newErrorResponse(http.StatusNotFound, "application/json", body))

		var apiErr *APIError
		if !errors.As(err, &apiErr) {
			t.Fatalf("expected *APIError, got %T: %v", err, err)
		}
		if apiErr.StatusCode != http.StatusNotFound {
			t.Errorf("StatusCode = %d, want 404", apiErr.StatusCode)
		}
		if apiErr.Code != "NOT_FOUND" {
			t.Errorf("Code = %q, want NOT_FOUND", apiErr.Code)
		}
		if apiErr.Title != "Not Found" || apiErr.Detail != "The blueprint was not found" {
			t.Errorf("Title/Detail = %q/%q", apiErr.Title, apiErr.Detail)
		}
		if apiErr.RequestID != "req-1" {
			t.Errorf("RequestID = %q, want req-1", apiErr.RequestID)
		}
		if !IsNotFound(err) {
			t.Error("IsNotFound = false, want true")
		}
		if IsConflict(err) {
			t.Error("IsConflict = true, want false")
		}
		if !IsNotFound(fmt.Errorf("wrapped: %w", err)) {
			t.Error("IsNotFound on a wrapped APIError = false, want true")
		}
	})

	t.Run("html_404", func(t *testing.T) {
		err := c.handleErrorResponse(newErrorResponse(http.StatusNotFound, "text/html", "<html><body>Not Found</body></html>"))

		if !IsNotFound(err) {
			t.Fatalf("IsNotFound = false for an HTML 404, err: %v", err)
		}
		var apiErr *APIError
		if !errors.As(err, &apiErr) {
			t.Fatalf("expected *APIError, got %T", err)
		}
		if !strings.Contains(apiErr.Detail, "Not Found") {
			t.Errorf("Detail = %q, want the body snippet", apiErr.Detail)
		}
	})

	t.Run("conflict_409", func(t *testing.T) {
		body := `{"errors":[{"id":"e1","status":"409","code":"CONFLICT","title":"Conflict","detail":"Server name already exists"}]}`
		err := c.handleErrorResponse(newErrorResponse(http.StatusConflict, "application/json", body))

		if !IsConflict(err) {
			t.Fatalf("IsConflict = false, err: %v", err)
		}
		if IsNotFound(err) {
			t.Error("IsNotFound = true for a 409")
		}
		var apiErr *APIError
		if !errors.As(err, &apiErr) {
			t.Fatalf("expected *APIError, got %T", err)
		}
		if apiErr.Detail != "Server name already exists" {
			t.Errorf("Detail = %q, want %q", apiErr.Detail, "Server name already exists")
		}
		if !strings.Contains(err.Error(), "Server name already exists") {
			t.Errorf("Error() = %q, want it to include the detail", err.Error())
		}
	})

	t.Run("long_body_snippet", func(t *testing.T) {
		err := c.handleErrorResponse(newErrorResponse(http.StatusBadGateway, "text/plain", strings.Repeat("x", 500)))
		var apiErr *APIError
		if !errors.As(err, &apiErr) {
			t.Fatalf("expected *APIError, got %T", err)
		}
		if got := len(strings.TrimSuffix(apiErr.Detail, "...")); got != 200 {
			t.Errorf("snippet length = %d, want 200", got)
		}
	})

	t.Run("long_body_snippet_multibyte", func(t *testing.T) {
		// "é" is two bytes; 199 ASCII bytes put the 200-byte limit in the middle of it.
		err := c.handleErrorResponse(newErrorResponse(http.StatusBadGateway, "text/plain", strings.Repeat("x", 199)+strings.Repeat("é", 50)))
		var apiErr *APIError
		if !errors.As(err, &apiErr) {
			t.Fatalf("expected *APIError, got %T", err)
		}
		if !utf8.ValidString(apiErr.Detail) {
			t.Errorf("snippet %q is not valid UTF-8", apiErr.Detail)
		}
		if want := strings.Repeat("x", 199) + "..."; apiErr.Detail != want {
			t.Errorf("snippet = %q, want %q", apiErr.Detail, want)
		}
	})

	t.Run("non_api_errors", func(t *testing.T) {
		if IsNotFound(nil) || IsConflict(nil) {
			t.Error("nil error reported as not found or conflict")
		}
		if IsNotFound(errors.New("NOT_FOUND")) {
			t.Error("plain error containing NOT_FOUND reported as not found")
		}
	})
}
