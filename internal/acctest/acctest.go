// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

// Package acctest holds the provider factories and pre-checks shared by every provider test, for both fake-backed tests (UseFake) and live acceptance tests (PreCheck).
package acctest

import (
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"

	"github.com/neilmartin83/terraform-provider-axm/internal/fakeapple"
	"github.com/neilmartin83/terraform-provider-axm/internal/provider"
)

// ProviderFactories serves the provider under the name "axm" for terraform-plugin-testing's ProtoV6ProviderFactories. Every call builds a fresh provider instance.
var ProviderFactories = map[string]func() (tfprotov6.ProviderServer, error){
	"axm": func() (tfprotov6.ProviderServer, error) {
		return providerserver.NewProtocol6WithError(provider.New("test")())()
	},
}

/*
UseFake points the provider at s for the rest of the test by setting the AXM_* environment variables with t.Setenv: the fake's API and token URLs, an empty AXM_ACCESS_TOKEN, a fake client and key ID, a P-256 private key generated for this test, the business.api scope, and AXM_MAX_REQUESTS_PER_SECOND=1000 so the rate limiter doesn't slow the test down.

Run fake-backed tests with resource.UnitTest, which does not need TF_ACC. Because it uses t.Setenv, a test calling UseFake cannot use t.Parallel.
*/
func UseFake(t *testing.T, s *fakeapple.Server) {
	t.Helper()
	t.Setenv("AXM_API_BASE_URL", s.URL)
	t.Setenv("AXM_TOKEN_URL", s.TokenURL)
	t.Setenv("AXM_ACCESS_TOKEN", "")
	t.Setenv("AXM_TEAM_ID", "")
	t.Setenv("AXM_CLIENT_ID", "BUSINESSAPI.fake-client")
	t.Setenv("AXM_KEY_ID", "fake-key")
	t.Setenv("AXM_PRIVATE_KEY", fakeapple.PrivateKeyPEM(t))
	t.Setenv("AXM_SCOPE", "business.api")
	t.Setenv("AXM_MAX_REQUESTS_PER_SECOND", "1000")
}

// PreCheck skips a live acceptance test unless TF_ACC is set and the credentials for a real organization are in the environment.
func PreCheck(t *testing.T) {
	t.Helper()
	if os.Getenv("TF_ACC") == "" {
		t.Skip("TF_ACC not set; skipping acceptance test")
	}
	for _, envVar := range []string{"AXM_CLIENT_ID", "AXM_KEY_ID", "AXM_PRIVATE_KEY", "AXM_SCOPE"} {
		if os.Getenv(envVar) == "" {
			t.Skipf("%s must be set for acceptance tests", envVar)
		}
	}
}

// PreCheckBusiness is PreCheck for endpoints that exist only in Apple Business, such as webhooks: it also skips unless AXM_SCOPE is business.api.
func PreCheckBusiness(t *testing.T) {
	t.Helper()
	PreCheck(t)
	if os.Getenv("AXM_SCOPE") != "business.api" {
		t.Skip("this test requires the business.api scope")
	}
}
