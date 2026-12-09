// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package main

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/neilmartin83/terraform-provider-axm/internal/fakeapple"
)

func TestAxmTokenCommand(t *testing.T) {
	home, tmp := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("TMPDIR", tmp)

	s := fakeapple.New(t)
	s.ThrottleTokens(1, "0")
	t.Setenv("AXM_CLIENT_ID", "BUSINESSAPI.fake-client")
	t.Setenv("AXM_KEY_ID", "fake-key")
	t.Setenv("AXM_PRIVATE_KEY", fakeapple.PrivateKeyPEM(t))
	t.Setenv("AXM_TEAM_ID", "")
	t.Setenv("AXM_SCOPE", "")
	t.Setenv("AXM_TOKEN_URL", s.TokenURL)

	var stdout, stderr bytes.Buffer
	if code := run(context.Background(), os.Getenv, &stdout, &stderr); code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}

	out := stdout.String()
	tok, ok := strings.CutSuffix(out, "\n")
	if !ok || tok == "" || strings.ContainsAny(tok, " \t\r\n") {
		t.Fatalf("stdout = %q, want exactly one access token and a newline", out)
	}
	if n := s.TokenRequests(); n != 2 {
		t.Errorf("token requests = %d, want 2 (one throttled, one retried)", n)
	}

	req, _ := http.NewRequest(http.MethodGet, s.URL+"/v1/mdmServers", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request with the printed token failed: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("the fake answered %d to the printed token, want 200", resp.StatusCode)
	}

	for _, dir := range []string{home, tmp} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("read %s: %v", dir, err)
		}
		if len(entries) != 0 {
			t.Errorf("%s has %d entries, want none (the command writes no files)", dir, len(entries))
		}
	}
}

func TestAxmTokenCommandMissingCredentials(t *testing.T) {
	for _, name := range []string{"AXM_CLIENT_ID", "AXM_KEY_ID", "AXM_PRIVATE_KEY", "AXM_TEAM_ID", "AXM_SCOPE", "AXM_TOKEN_URL"} {
		t.Setenv(name, "")
	}

	var stdout, stderr bytes.Buffer
	if code := run(context.Background(), os.Getenv, &stdout, &stderr); code != 1 {
		t.Fatalf("exit code %d, want 1", code)
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout = %q, want empty on error", stdout.String())
	}
	if !strings.Contains(stderr.String(), "AXM_CLIENT_ID") {
		t.Errorf("stderr = %q, want it to name AXM_CLIENT_ID", stderr.String())
	}
}
