// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package common

import (
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/diag"

	"github.com/neilmartin83/terraform-provider-axm/internal/client"
)

const businessScope = "business.api"

// RequireBusinessScope reports whether c uses the business.api scope, adding an error when it does not. A nil client is an error too, so a caller that needs a client never goes ahead without one. Configure methods, which run before the provider is configured, check for a nil client first.
func RequireBusinessScope(c *client.Client, diags *diag.Diagnostics, constructName string) bool {
	if c == nil {
		diags.AddError(
			"Provider not configured",
			fmt.Sprintf("%s needs a configured provider, but none was available. This is a bug in the provider; please report it.", constructName),
		)
		return false
	}
	if c.Scope() == businessScope {
		return true
	}
	diags.AddError(
		"Unsupported Scope",
		fmt.Sprintf("%s is only available when scope is set to %q.", constructName, businessScope),
	)
	return false
}
