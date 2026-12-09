// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/http"
	"strings"

	"github.com/hashicorp/terraform-plugin-log/tflog"
	"github.com/neilmartin83/terraform-provider-axm/internal/client"
)

// Ensure TerraformLogger implements client.Logger interface
var _ client.Logger = (*TerraformLogger)(nil)

// TerraformLogger implements the client.Logger interface using tflog
type TerraformLogger struct{}

// NewTerraformLogger creates a new TerraformLogger
func NewTerraformLogger() *TerraformLogger {
	return &TerraformLogger{}
}

const (
	redactedValue         = "[REDACTED]"
	nonJSONRedactedBody   = "[non-JSON body redacted]"
	maxLoggedResponseBody = 5000
)

// sensitiveKeySuffixes are matched against the whole key name or the end of it, so "pin" catches "pin" and "newPin" but not "shipping" or "pinnedVersion".
var sensitiveKeySuffixes = []string{"pin", "token", "secret"}

// sensitiveKeySubstrings are matched anywhere in the key name.
var sensitiveKeySubstrings = []string{"downloadurl", "assertion", "password", "passcode"}

// sensitiveHeaders are header names whose values are never logged.
var sensitiveHeaders = []string{"Authorization", "Proxy-Authorization", "Set-Cookie", "Cookie"}

// isSensitiveKey reports whether a JSON object key names a secret or signed URL, case-insensitively.
func isSensitiveKey(key string) bool {
	key = strings.ToLower(key)
	for _, suffix := range sensitiveKeySuffixes {
		if strings.HasSuffix(key, suffix) {
			return true
		}
	}
	for _, substring := range sensitiveKeySubstrings {
		if strings.Contains(key, substring) {
			return true
		}
	}
	return false
}

// redactValue replaces the value of every sensitive key, at any depth, with "[REDACTED]".
func redactValue(v any) any {
	switch value := v.(type) {
	case map[string]any:
		for key, child := range value {
			if isSensitiveKey(key) {
				value[key] = redactedValue
			} else {
				value[key] = redactValue(child)
			}
		}
	case []any:
		for i, child := range value {
			value[i] = redactValue(child)
		}
	}
	return v
}

/*
redactJSON returns body as deterministic compact JSON with the values of sensitive keys (secrets, tokens, PINs, passwords, assertions and signed download URLs) at any depth replaced by "[REDACTED]".

A body that is not valid JSON cannot be inspected, so it is replaced wholesale by the JSON string "[non-JSON body redacted]" rather than logged as is.
*/
func redactJSON(body []byte) []byte {
	placeholder := []byte(`"` + nonJSONRedactedBody + `"`)

	var obj any
	if err := json.Unmarshal(body, &obj); err != nil {
		return placeholder
	}

	redacted, err := json.Marshal(redactValue(obj), json.Deterministic(true))
	if err != nil {
		return placeholder
	}
	return redacted
}

// prettyPrintJSON redacts a JSON body and formats it for readability.
func prettyPrintJSON(data []byte) string {
	redacted := redactJSON(data)

	var obj any
	if err := json.Unmarshal(redacted, &obj); err != nil {
		return string(redacted)
	}

	pretty, err := json.Marshal(obj, jsontext.WithIndent("  "), json.Deterministic(true))
	if err != nil {
		return string(redacted)
	}

	return string(pretty)
}

// redactHeaders flattens headers for logging, replacing the values of credential-bearing headers with "[REDACTED]".
func redactHeaders(headers http.Header) map[string]any {
	headerMap := make(map[string]any, len(headers))
	for key, values := range headers {
		sensitive := false
		for _, name := range sensitiveHeaders {
			if strings.EqualFold(key, name) {
				sensitive = true
				break
			}
		}
		switch {
		case sensitive:
			headerMap[key] = redactedValue
		case len(values) == 1:
			headerMap[key] = values[0]
		default:
			headerMap[key] = values
		}
	}
	return headerMap
}

// LogRequest logs HTTP request details using tflog at DEBUG level, with secrets redacted from the body
func (l *TerraformLogger) LogRequest(ctx context.Context, method, url string, body []byte) {
	fields := map[string]any{
		"method": method,
		"url":    url,
	}

	if len(body) > 0 {
		fields["request_body"] = prettyPrintJSON(body)
	}

	tflog.Debug(ctx, "HTTP Request", fields)
}

// LogResponse logs HTTP response details using tflog at DEBUG level, with secrets redacted from the headers and body
func (l *TerraformLogger) LogResponse(ctx context.Context, statusCode int, headers http.Header, body []byte) {
	fields := map[string]any{
		"status_code": statusCode,
	}

	if len(headers) > 0 {
		fields["headers"] = redactHeaders(headers)
	}

	if len(body) > 0 {
		// Redact first and truncate the result, so a long body can never cut a secret in half and leak the remainder.
		bodyStr := prettyPrintJSON(body)
		if len(bodyStr) > maxLoggedResponseBody {
			bodyStr = bodyStr[:maxLoggedResponseBody] + "... (truncated)"
		}
		fields["response_body"] = bodyStr
	}

	tflog.Debug(ctx, "HTTP Response", fields)
}

// LogAuth logs authentication-related events using tflog at DEBUG level
func (l *TerraformLogger) LogAuth(ctx context.Context, message string, fields map[string]any) {
	tflog.Debug(ctx, message, fields)
}
