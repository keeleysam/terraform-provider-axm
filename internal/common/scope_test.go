// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package common

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"

	"github.com/neilmartin83/terraform-provider-axm/internal/client"
)

func TestRequireBusinessScope(t *testing.T) {
	businessClient, err := client.New(client.ClientOptions{
		BaseURL:    "https://example.com",
		TeamID:     "team",
		ClientID:   "client",
		KeyID:      "key",
		Scope:      "business.api",
		PrivateKey: "key",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var diags diag.Diagnostics
	if ok := RequireBusinessScope(businessClient, &diags, "axm_blueprint"); !ok {
		t.Fatal("expected business scope to be accepted")
	}

	schoolClient, err := client.New(client.ClientOptions{
		BaseURL:    "https://example.com",
		TeamID:     "team",
		ClientID:   "client",
		KeyID:      "key",
		Scope:      "school.api",
		PrivateKey: "key",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	diags = diag.Diagnostics{}
	if ok := RequireBusinessScope(schoolClient, &diags, "axm_blueprint"); ok {
		t.Fatal("expected school scope to be rejected")
	}
	if !diags.HasError() {
		t.Fatal("expected diagnostics to include an error")
	}

	diags = diag.Diagnostics{}
	if ok := RequireBusinessScope(nil, &diags, "Deleting an MDM server"); ok {
		t.Fatal("expected a nil client to be rejected")
	}
	if !diags.HasError() {
		t.Fatal("expected a nil client to add an error, so callers never silently skip their work")
	}
}
