// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package org_device_release_test

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/action"
	"github.com/hashicorp/terraform-plugin-framework/action/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/neilmartin83/terraform-provider-axm/internal/acctest"
	"github.com/neilmartin83/terraform-provider-axm/internal/actions/org_device_release"
	"github.com/neilmartin83/terraform-provider-axm/internal/fakeapple"
)

// The iPhone 8 serial numbers the project's live checks use, here only as data for the fake.
const (
	serialA = "F4GX2FTFJC6F"
	serialB = "FFNX66MNJC6C"
	serialC = "C8RX80M0JC6C"
)

func TestOrgDeviceReleaseActionMetadata(t *testing.T) {
	resp := action.MetadataResponse{}
	org_device_release.NewOrgDeviceReleaseAction().Metadata(context.Background(), action.MetadataRequest{ProviderTypeName: "axm"}, &resp)
	if resp.TypeName != "axm_org_device_release" {
		t.Fatalf("expected axm_org_device_release, got %q", resp.TypeName)
	}
}

// TestOrgDeviceReleaseActionSchema pins the attribute set, so a confirmation or "allow destructive" gate cannot appear (Samuel: none), and checks that the description carries the warning.
func TestOrgDeviceReleaseActionSchema(t *testing.T) {
	resp := action.SchemaResponse{}
	org_device_release.NewOrgDeviceReleaseAction().Schema(context.Background(), action.SchemaRequest{}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("schema diagnostics: %v", resp.Diagnostics)
	}

	var names []string
	for name := range resp.Schema.Attributes {
		names = append(names, name)
	}
	slices.Sort(names)
	if want := []string{"serial_numbers", "timeouts"}; !slices.Equal(names, want) {
		t.Errorf("unexpected attributes (no gate attribute may exist):\n got %v\nwant %v", names, want)
	}
	if len(resp.Schema.Blocks) != 0 {
		t.Errorf("expected no blocks, got %v", resp.Schema.Blocks)
	}
	if a, ok := resp.Schema.Attributes["serial_numbers"].(schema.SetAttribute); !ok || !a.Required {
		t.Errorf("serial_numbers must be a required set, got %#v", resp.Schema.Attributes["serial_numbers"])
	}
	for _, warning := range []string{"permanently", "reseller", "Apple Configurator", "cannot be undone"} {
		if !strings.Contains(resp.Schema.MarkdownDescription, warning) {
			t.Errorf("expected the description to mention %q", warning)
		}
	}
}

// seed starts a fake with three devices in the organization and points the provider at it. serialA is assigned to a server, enrolled in built-in device management and in a blueprint, to show what release removes.
func seed(t *testing.T) (*fakeapple.Server, string) {
	t.Helper()
	s := fakeapple.New(t)
	server := s.AddMdmServer("fleet")
	for _, serial := range []string{serialA, serialB, serialC} {
		s.AddOrgDevice(serial, "iPhone")
	}
	s.SetAssigned(serialA, server)
	s.AddMdmDevice(fakeapple.MdmDevice{SerialNumber: serialA, ProductFamily: "PRODUCT_FAMILY_IPHONE", Platform: "PLATFORM_IOS"})
	blueprint := s.AddBlueprint("phones", map[string][]string{"orgDevices": {serialA, serialB}})
	acctest.UseFake(t, s)
	return s, blueprint
}

// triggerConfig runs the action once, when terraform_data.trigger is created; extra is placed before it (variables, data sources).
func triggerConfig(extra, body string) string {
	return fmt.Sprintf(`
%s

action "axm_org_device_release" "test" {
  config {
%s
  }
}

resource "terraform_data" "trigger" {
  input = "run"

  lifecycle {
    action_trigger {
      events  = [after_create]
      actions = [action.axm_org_device_release.test]
    }
  }
}
`, extra, body)
}

func releaseBodies(s *fakeapple.Server) []string {
	var bodies []string
	for _, r := range s.Requests() {
		if r.Method == "POST" && r.Path == "/v1/orgDeviceActivities" {
			bodies = append(bodies, r.Body)
		}
	}
	return bodies
}

func assertBody(t *testing.T, got, want string) {
	t.Helper()
	var g, w any
	if err := json.Unmarshal([]byte(got), &g); err != nil {
		t.Fatalf("activity body is not JSON: %v", err)
	}
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatalf("expected body is not JSON: %v", err)
	}
	if !reflect.DeepEqual(g, w) {
		t.Errorf("unexpected activity body:\n got %s\nwant %s", got, want)
	}
}

// TestOrgDeviceReleaseAction_release sends one RELEASE_DEVICES activity for the serial numbers, with the body of Apple's "Create an OrgDeviceActivity" page and no mdmServer relationship, and waits for it to complete.
func TestOrgDeviceReleaseAction_release(t *testing.T) {
	s, blueprint := seed(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps:                    []resource.TestStep{{Config: triggerConfig("", fmt.Sprintf(`    serial_numbers = [%q, %q]`, serialA, serialB))}},
	})

	bodies := releaseBodies(s)
	if len(bodies) != 1 {
		t.Fatalf("expected exactly one POST /v1/orgDeviceActivities, got %d", len(bodies))
	}
	assertBody(t, bodies[0], fmt.Sprintf(`{"data":{"type":"orgDeviceActivities","attributes":{"activityType":"RELEASE_DEVICES"},"relationships":{"devices":{"data":[{"type":"orgDevices","id":%q},{"type":"orgDevices","id":%q}]}}}}`, serialA, serialB))

	if all := s.Activities(); len(all) != 1 || all[0].ActivityType != "RELEASE_DEVICES" || all[0].SubStatus != "COMPLETED_WITH_SUCCESS" {
		t.Fatalf("expected one completed RELEASE_DEVICES activity, got %+v", all)
	}
	for _, serial := range []string{serialA, serialB} {
		if !s.Released(serial) {
			t.Errorf("%s was not released", serial)
		}
	}
	if s.Released(serialC) {
		t.Errorf("%s was not in the activity but was released", serialC)
	}
	if got := s.Assigned(serialA); got != "" {
		t.Errorf("released device still assigned to %q", got)
	}
	if got := s.Blueprint(blueprint).Relationships["orgDevices"]; len(got) != 0 {
		t.Errorf("released devices must leave their blueprints, got %v", got)
	}
}

// TestOrgDeviceReleaseAction_validation checks the serial number list at plan time; no activity may reach Apple.
func TestOrgDeviceReleaseAction_validation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		config string
		err    string
	}{
		{"more than 100 serial numbers", `serial_numbers = [for i in range(101) : format("SERIAL%04d", i)]`, `(?s)serial_numbers.*at most 100`},
		{"no serial numbers", `serial_numbers = []`, `(?s)serial_numbers.*at least 1`},
		{"empty serial number", `serial_numbers = [""]`, `(?s)serial_numbers.*at least 1`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, _ := seed(t)
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: acctest.ProviderFactories,
				Steps: []resource.TestStep{{
					Config:      triggerConfig("", "    "+tc.config),
					ExpectError: regexp.MustCompile(tc.err),
				}},
			})
			if n := len(releaseBodies(s)); n != 0 {
				t.Errorf("an invalid configuration must not send an activity, sent %d", n)
			}
		})
	}
}

// TestOrgDeviceReleaseAction_dataSource scopes the serial numbers with a data source, as the documentation's worked example does.
func TestOrgDeviceReleaseAction_dataSource(t *testing.T) {
	s, _ := seed(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{Config: triggerConfig(fmt.Sprintf(`
data "axm_org_devices" "retired" {
  serial_number = [%q, "NOTINORG0001"]
}
`, serialC), `    serial_numbers = [for d in data.axm_org_devices.retired.devices : d.serial_number]`)}},
	})

	if all := s.Activities(); len(all) != 1 || !slices.Equal(all[0].Serials, []string{serialC}) {
		t.Fatalf("expected one activity for %s only, got %+v", serialC, all)
	}
	if !s.Released(serialC) || s.Released(serialA) || s.Released(serialB) {
		t.Errorf("only %s should have been released", serialC)
	}
}

// TestOrgDeviceReleaseAction_partialFailure releases one device and fails another (already released): the action fails, names the failed serial number, and the other device stays released.
func TestOrgDeviceReleaseAction_partialFailure(t *testing.T) {
	s, _ := seed(t)
	s.SetReleased(serialB)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config:      triggerConfig("", fmt.Sprintf(`    serial_numbers = [%q, %q]`, serialA, serialB)),
			ExpectError: regexp.MustCompile(`(?s)Release Failed.*COMPLETED_WITH_ERROR.*` + serialB),
		}},
	})
	if !s.Released(serialA) {
		t.Errorf("%s should have been released despite the other device failing", serialA)
	}
}

func TestOrgDeviceReleaseAction_failure(t *testing.T) {
	s, _ := seed(t)
	s.SetActivityOutcome("COMPLETED_WITH_FAILURE")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config:      triggerConfig("", fmt.Sprintf(`    serial_numbers = [%q, %q]`, serialA, serialB)),
			ExpectError: regexp.MustCompile(`(?s)Release Failed.*COMPLETED_WITH_FAILURE.*` + serialA + `.*` + serialB),
		}},
	})
	if s.Released(serialA) || s.Released(serialB) {
		t.Errorf("a failed activity released a device")
	}
}

// TestOrgDeviceReleaseAction_unknownSerial covers Apple refusing the whole request (409) because a serial number is not in the organization.
func TestOrgDeviceReleaseAction_unknownSerial(t *testing.T) {
	s, _ := seed(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config:      triggerConfig("", fmt.Sprintf(`    serial_numbers = [%q, "NOTINORG0001"]`, serialA)),
			ExpectError: regexp.MustCompile(`(?s)Release Failed.*Apple\s+refused.*NOTINORG0001.*so\s+none\s+were\s+released`),
		}},
	})
	if s.Released(serialA) {
		t.Errorf("Apple refused the request, so %s must not be released", serialA)
	}
}

// TestOrgDeviceReleaseAction_noAnswer covers the create request failing without an answer from Apple: it may have reached Apple, so the message must not claim that nothing was released.
func TestOrgDeviceReleaseAction_noAnswer(t *testing.T) {
	s, _ := seed(t)
	s.DropNext("POST", "/v1/orgDeviceActivities")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config:      triggerConfig("", fmt.Sprintf(`    serial_numbers = [%q]`, serialA)),
			ExpectError: regexp.MustCompile(`(?s)Release Failed.*without\s+an\s+answer\s+from\s+Apple.*may\s+still\s+have\s+reached\s+Apple.*released_from_org_date_time`),
		}},
	})
}

func TestOrgDeviceReleaseAction_timeout(t *testing.T) {
	s, _ := seed(t)
	s.HoldActivities(true)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config: triggerConfig("", fmt.Sprintf(`    serial_numbers = [%q, %q]
    timeouts = {
      invoke = "1s"
    }`, serialA, serialB)),
			ExpectError: regexp.MustCompile(`(?s)Release Timed Out.*` + serialA + `.*` + serialB + `.*axm_org_device_activity\s+data\s+source`),
		}},
	})
	if got := s.Activities(); len(got) != 1 {
		t.Errorf("expected one activity, got %v", got)
	}
}

func TestOrgDeviceReleaseAction_invoke(t *testing.T) {
	s, _ := seed(t)

	out, err := acctest.InvokeAction(t, fmt.Sprintf(`
action "axm_org_device_release" "test" {
  config {
    serial_numbers = [%q]
  }
}
`, serialB), "action.axm_org_device_release.test")
	if err != nil {
		t.Fatalf("terraform apply -invoke: %v\n%s", err, out)
	}
	all := s.Activities()
	if len(all) != 1 || all[0].ActivityType != "RELEASE_DEVICES" || !slices.Equal(all[0].Serials, []string{serialB}) {
		t.Fatalf("expected one RELEASE_DEVICES activity for %s, got %+v", serialB, all)
	}
	if !regexp.MustCompile(`Released 1 device\(s\) from the organization \(activity ` + all[0].ID + `\)`).MatchString(out) {
		t.Errorf("expected the progress message in Terraform's output:\n%s", out)
	}
}
