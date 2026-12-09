// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-log/tflogtest"
)

func TestRedactJSON(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "downloadUrl", in: `{"downloadUrl":"https://blobstore.example/x?sig=abc","id":"1"}`, want: `{"downloadUrl":"[REDACTED]","id":"1"}`},
		{name: "access_token", in: `{"access_token":"abc","token_type":"Bearer"}`, want: `{"access_token":"[REDACTED]","token_type":"Bearer"}`},
		{name: "client_assertion", in: `{"client_assertion":"eyJ"}`, want: `{"client_assertion":"[REDACTED]"}`},
		{name: "secret", in: `{"secret":"s3"}`, want: `{"secret":"[REDACTED]"}`},
		{name: "webhookSecret_suffix", in: `{"webhookSecret":"s3"}`, want: `{"webhookSecret":"[REDACTED]"}`},
		{name: "password", in: `{"password":"p"}`, want: `{"password":"[REDACTED]"}`},
		{name: "newPassword", in: `{"newPassword":"p"}`, want: `{"newPassword":"[REDACTED]"}`},
		{name: "currentPassword", in: `{"currentPassword":"p"}`, want: `{"currentPassword":"[REDACTED]"}`},
		{name: "passcode", in: `{"unlockPasscode":"1234"}`, want: `{"unlockPasscode":"[REDACTED]"}`},
		{name: "pin", in: `{"pin":"123456"}`, want: `{"pin":"[REDACTED]"}`},
		{name: "newPin_suffix", in: `{"newPin":"123456"}`, want: `{"newPin":"[REDACTED]"}`},
		{name: "token", in: `{"token":"t"}`, want: `{"token":"[REDACTED]"}`},
		{name: "case_insensitive", in: `{"PIN":"1","Token":"t","DOWNLOADURL":"u"}`, want: `{"DOWNLOADURL":"[REDACTED]","PIN":"[REDACTED]","Token":"[REDACTED]"}`},
		{name: "nested_and_arrays", in: `{"data":[{"attributes":{"downloadUrl":"u","name":"n"}},{"x":{"pin":"1"}}]}`, want: `{"data":[{"attributes":{"downloadUrl":"[REDACTED]","name":"n"}},{"x":{"pin":"[REDACTED]"}}]}`},
		{name: "non_string_value", in: `{"token":{"a":1},"pin":12}`, want: `{"pin":"[REDACTED]","token":"[REDACTED]"}`},
		{name: "unredacted_lookalikes", in: `{"shipping":"fast","pinnedVersion":"1.2","tokens":"x","name":"n","count":3}`, want: `{"count":3,"name":"n","pinnedVersion":"1.2","shipping":"fast","tokens":"x"}`},
		{name: "non_json", in: `<html>secret</html>`, want: `"[non-JSON body redacted]"`},
		{name: "empty", in: ``, want: `"[non-JSON body redacted]"`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := string(redactJSON([]byte(tt.in)))
			if got != tt.want {
				t.Fatalf("redactJSON(%s)\n got: %s\nwant: %s", tt.in, got, tt.want)
			}
		})
	}
}

func captureLogs(t *testing.T, fn func(ctx context.Context)) string {
	t.Helper()
	var buf bytes.Buffer
	ctx := tflogtest.RootLogger(context.Background(), &buf)
	fn(ctx)
	return buf.String()
}

func TestLogResponseRedacts(t *testing.T) {
	body := []byte(`{"data":{"attributes":{"downloadUrl":"https://blobstore.example.com/log?sig=abc"}}}`)
	headers := http.Header{
		"Authorization": {"Bearer super-secret-token"},
		"Set-Cookie":    {"session=cookie-value", "other=cookie-two"},
		"Content-Type":  {"application/json"},
	}

	out := captureLogs(t, func(ctx context.Context) {
		NewTerraformLogger().LogResponse(ctx, http.StatusOK, headers, body)
	})

	for _, leaked := range []string{"blobstore", "super-secret-token", "cookie-value", "cookie-two"} {
		if strings.Contains(out, leaked) {
			t.Errorf("log output leaked %q: %s", leaked, out)
		}
	}
	if !strings.Contains(out, "[REDACTED]") || !strings.Contains(out, "application/json") {
		t.Errorf("expected redaction marker and unrelated header in output: %s", out)
	}
}

func TestLogResponseRedactsNonJSON(t *testing.T) {
	out := captureLogs(t, func(ctx context.Context) {
		NewTerraformLogger().LogResponse(ctx, http.StatusBadGateway, nil, []byte("upstream said token=abc123"))
	})
	if strings.Contains(out, "abc123") || !strings.Contains(out, "non-JSON body redacted") {
		t.Errorf("unexpected output: %s", out)
	}
}

func TestLogRequestRedactsWebhookSecret(t *testing.T) {
	body := []byte(`{"data":{"type":"webhooks","attributes":{"name":"n","secret":"hook-secret-value","url":"https://example.com/hook"}}}`)

	out := captureLogs(t, func(ctx context.Context) {
		NewTerraformLogger().LogRequest(ctx, http.MethodPost, "https://api-business.apple.com/v1/webhooks", body)
	})

	if strings.Contains(out, "hook-secret-value") {
		t.Errorf("log output leaked the webhook secret: %s", out)
	}
	if !strings.Contains(out, "https://example.com/hook") {
		t.Errorf("expected unrelated request fields to stay in the log: %s", out)
	}
}

func TestLogResponseTruncatesAfterRedaction(t *testing.T) {
	body := []byte(`{"downloadUrl":"https://blobstore.example.com/x","pad":"` + strings.Repeat("a", 6000) + `"}`)

	out := captureLogs(t, func(ctx context.Context) {
		NewTerraformLogger().LogResponse(ctx, http.StatusOK, nil, body)
	})

	if strings.Contains(out, "blobstore") {
		t.Errorf("log output leaked the signed URL: %s", out)
	}
	if !strings.Contains(out, "(truncated)") {
		t.Errorf("expected long bodies to be truncated: %.200s", out)
	}
	var line map[string]any
	if err := json.Unmarshal([]byte(strings.SplitN(out, "\n", 2)[0]), &line); err != nil {
		t.Fatalf("log line is not JSON: %v", err)
	}
	if reflect.TypeOf(line["response_body"]).Kind() != reflect.String {
		t.Errorf("response_body should be a string: %#v", line["response_body"])
	}
}

func TestLogRequestRedactsCommandPasswords(t *testing.T) {
	body := []byte(`{"data":{"type":"mdmCommandExecutions","attributes":{"commandType":"SET_FIRMWARE_PASSWORD","channel":"DEVICE","targets":[{"serialNumber":"C02XK0AAJGH5"}],"commandParam":{"newPassword":"new-secret-1","currentPassword":"old-secret-2","password":"other-secret-3"}}}}`)

	out := captureLogs(t, func(ctx context.Context) {
		NewTerraformLogger().LogRequest(ctx, http.MethodPost, "https://api-business.apple.com/v1/mdmCommandExecutions", body)
	})

	for _, secret := range []string{"new-secret-1", "old-secret-2", "other-secret-3"} {
		if strings.Contains(out, secret) {
			t.Errorf("log output leaked a command password: %s", out)
		}
	}
	if !strings.Contains(out, "C02XK0AAJGH5") || !strings.Contains(out, "SET_FIRMWARE_PASSWORD") {
		t.Errorf("expected the serial number and command type to stay in the log: %s", out)
	}
}
