// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package provider_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/compare"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/neilmartin83/terraform-provider-axm/internal/acctest"
	"github.com/neilmartin83/terraform-provider-axm/internal/fakeapple"
)

// pluralDataSources are the data sources that list things, with the arguments each one needs. Every one is declared twice with the same arguments, as "a" and "b".
var pluralDataSources = map[string]string{
	"axm_apps": "",
	"axm_audit_events": `start_timestamp = "2026-11-01T00:00:00Z"
  end_timestamp   = "2026-11-02T00:00:00Z"`,
	"axm_blueprints":           "",
	"axm_configurations":       "",
	"axm_mdm_devices":          "",
	"axm_mdm_servers":          "",
	"axm_org_devices":          "",
	"axm_organizational_units": "",
	"axm_packages":             "",
	"axm_user_groups":          "",
	"axm_users":                "",
	"axm_webhooks":             "",
	"axm_webhook_deliveries":   `webhook_id = "%s"`,
}

func pluralConfig(webhookID string, differing map[string]string) string {
	var b strings.Builder
	for typeName, args := range pluralDataSources {
		if strings.Contains(args, "%s") {
			args = fmt.Sprintf(args, webhookID)
		}
		fmt.Fprintf(&b, "data %q \"a\" {\n  %s\n}\n", typeName, args)
		if extra, ok := differing[typeName]; ok {
			args += "\n  " + extra
		}
		fmt.Fprintf(&b, "data %q \"b\" {\n  %s\n}\n", typeName, args)
	}
	return b.String()
}

func sameIDChecks() []statecheck.StateCheck {
	var checks []statecheck.StateCheck
	for typeName := range pluralDataSources {
		checks = append(checks, statecheck.CompareValuePairs(
			fmt.Sprintf("data.%s.a", typeName), tfjsonpath.New("id"),
			fmt.Sprintf("data.%s.b", typeName), tfjsonpath.New("id"),
			compare.ValuesSame()))
	}
	return checks
}

// TestPluralDataSourceIDsDeterministic reads every plural data source twice with the same arguments and expects the same id both times, so a read does not show as a change in a plan. It also checks that an id depends on the arguments, for the data sources that take some.
func TestPluralDataSourceIDsDeterministic(t *testing.T) {
	s := fakeapple.New(t)
	webhookID := s.AddWebhook("hook", "https://example.com/hook", "ORG_DEVICE_ATTRIBUTE_CHANGED")
	acctest.UseFake(t, s)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config:            pluralConfig(webhookID, nil),
			ConfigStateChecks: sameIDChecks(),
		}},
	})
}

func TestPluralDataSourceIDsDependOnArguments(t *testing.T) {
	s := fakeapple.New(t)
	webhookID := s.AddWebhook("hook", "https://example.com/hook", "ORG_DEVICE_ATTRIBUTE_CHANGED")
	acctest.UseFake(t, s)

	differing := map[string]string{
		"axm_audit_events":       `event_type = "ACCOUNT_SIGN_IN"`,
		"axm_webhook_deliveries": `delivery_state = "FAILED"`,
	}
	var checks []statecheck.StateCheck
	for typeName := range differing {
		checks = append(checks, statecheck.CompareValuePairs(
			fmt.Sprintf("data.%s.a", typeName), tfjsonpath.New("id"),
			fmt.Sprintf("data.%s.b", typeName), tfjsonpath.New("id"),
			compare.ValuesDiffer()))
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config:            pluralConfig(webhookID, differing),
			ConfigStateChecks: checks,
		}},
	})
}
