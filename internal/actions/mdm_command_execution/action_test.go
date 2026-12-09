// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package mdm_command_execution_test

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/action"
	"github.com/hashicorp/terraform-plugin-framework/action/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/neilmartin83/terraform-provider-axm/internal/acctest"
	"github.com/neilmartin83/terraform-provider-axm/internal/actions/mdm_command_execution"
	"github.com/neilmartin83/terraform-provider-axm/internal/fakeapple"
)

// Serial numbers from the examples on Apple's command execution pages.
const (
	serialA = "DNQG1234ABCD"
	serialB = "FVFX5678EFGH"
)

func TestMdmCommandExecutionActionMetadata(t *testing.T) {
	resp := action.MetadataResponse{}
	mdm_command_execution.NewMdmCommandExecutionAction().Metadata(context.Background(), action.MetadataRequest{ProviderTypeName: "axm"}, &resp)
	if resp.TypeName != "axm_mdm_command_execution" {
		t.Fatalf("expected axm_mdm_command_execution, got %q", resp.TypeName)
	}
}

// TestMdmCommandExecutionActionSchema pins the attribute set, so a confirmation or "allow destructive" gate cannot appear (Samuel: none), and checks that every password parameter is write-only, which is how an action attribute accepts ephemeral values (action attributes cannot be marked Sensitive).
func TestMdmCommandExecutionActionSchema(t *testing.T) {
	resp := action.SchemaResponse{}
	mdm_command_execution.NewMdmCommandExecutionAction().Schema(context.Background(), action.SchemaRequest{}, &resp)
	if resp.Diagnostics.HasError() {
		t.Fatalf("schema diagnostics: %v", resp.Diagnostics)
	}

	var names []string
	for name := range resp.Schema.Attributes {
		names = append(names, name)
	}
	slices.Sort(names)
	want := []string{"command_type", "current_password", "disallow_proximity_setup", "footnote", "key_type", "message", "new_password", "password", "phone_number", "preserve_data_plan", "serial_numbers", "timeouts"}
	if !slices.Equal(names, want) {
		t.Errorf("unexpected attributes (no gate attribute may exist):\n got %v\nwant %v", names, want)
	}
	if len(resp.Schema.Blocks) != 0 {
		t.Errorf("expected no blocks, got %v", resp.Schema.Blocks)
	}

	for _, name := range []string{"new_password", "current_password", "password"} {
		a, ok := resp.Schema.Attributes[name].(schema.StringAttribute)
		if !ok || !a.WriteOnly || !a.Optional {
			t.Errorf("%s must be an optional write-only string, got %#v", name, resp.Schema.Attributes[name])
		}
	}
	for _, name := range []string{"message", "phone_number", "footnote", "key_type"} {
		if a := resp.Schema.Attributes[name].(schema.StringAttribute); a.WriteOnly {
			t.Errorf("%s is not a secret and should not be write-only", name)
		}
	}
	for _, warning := range []string{"ERASE_DEVICE", "CLEAR_PASSCODE", "SET_RECOVERY_LOCK", "SET_FIRMWARE_PASSWORD", "built-in device management"} {
		if !strings.Contains(resp.Schema.MarkdownDescription, warning) {
			t.Errorf("expected the description to mention %q", warning)
		}
	}
}

// seed starts a fake with serialA and serialB enrolled in Apple's built-in device management and points the provider at it.
func seed(t *testing.T) *fakeapple.Server {
	t.Helper()
	s := fakeapple.New(t)
	s.AddMdmDevice(fakeapple.MdmDevice{SerialNumber: serialA, ProductFamily: "PRODUCT_FAMILY_IPHONE", Platform: "PLATFORM_IOS"})
	s.AddMdmDevice(fakeapple.MdmDevice{SerialNumber: serialB, ProductFamily: "PRODUCT_FAMILY_MAC", Platform: "PLATFORM_MACOS"})
	acctest.UseFake(t, s)
	return s
}

// triggerConfig runs the action once, when terraform_data.trigger is created; extra is placed before it (variables, data sources).
func triggerConfig(extra, body string) string {
	return fmt.Sprintf(`
%s

action "axm_mdm_command_execution" "test" {
  config {
%s
  }
}

resource "terraform_data" "trigger" {
  input = "run"

  lifecycle {
    action_trigger {
      events  = [after_create]
      actions = [action.axm_mdm_command_execution.test]
    }
  }
}
`, extra, body)
}

func commandBodies(s *fakeapple.Server) []string {
	var bodies []string
	for _, r := range s.Requests() {
		if r.Method == "POST" && r.Path == "/v1/mdmCommandExecutions" {
			bodies = append(bodies, r.Body)
		}
	}
	return bodies
}

func assertBody(t *testing.T, got, want string) {
	t.Helper()
	var g, w any
	if err := json.Unmarshal([]byte(got), &g); err != nil {
		t.Fatalf("command body is not JSON: %v", err)
	}
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatalf("expected body is not JSON: %v", err)
	}
	if !reflect.DeepEqual(g, w) {
		t.Errorf("unexpected command body:\n got %s\nwant %s", got, want)
	}
}

// TestMdmCommandExecutionAction_commandTypes sends each of Apple's nine command types and compares the request body with the shape on Apple's "Execute a Device Management Command" page and the MdmCommandParams member names.
func TestMdmCommandExecutionAction_commandTypes(t *testing.T) {
	for _, tc := range []struct {
		commandType string
		config      string
		param       string
	}{
		{"DEVICE_LOCK", `message = "This device has been locked by your administrator."
    phone_number = "1-800-555-0199"`, `{"message":"This device has been locked by your administrator.","phoneNumber":"1-800-555-0199"}`},
		{"ERASE_DEVICE", `preserve_data_plan = true
    disallow_proximity_setup = false`, `{"preserveDataPlan":true,"disallowProximitySetup":false}`},
		{"CLEAR_PASSCODE", ``, ``},
		{"SET_RECOVERY_LOCK", `new_password = "new-recovery"
    current_password = "old-recovery"`, `{"newPassword":"new-recovery","currentPassword":"old-recovery"}`},
		{"ROTATE_FILE_VAULT_KEY", `key_type = "personal"`, `{"keyType":"personal"}`},
		{"SET_FIRMWARE_PASSWORD", `new_password = "new-firmware"
    current_password = "old-firmware"
    password = "firmware"`, `{"newPassword":"new-firmware","currentPassword":"old-firmware","password":"firmware"}`},
		{"ENABLE_LOST_MODE", `message = "Please return this iPhone"
    phone_number = "1-800-555-0199"
    footnote = "Reward offered"`, `{"message":"Please return this iPhone","phoneNumber":"1-800-555-0199","footnote":"Reward offered"}`},
		{"DISABLE_LOST_MODE", ``, ``},
		{"PLAY_LOST_MODE_SOUND", ``, ``},
	} {
		t.Run(tc.commandType, func(t *testing.T) {
			s := seed(t)
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: acctest.ProviderFactories,
				Steps: []resource.TestStep{{Config: triggerConfig("", fmt.Sprintf(`    command_type   = %q
    serial_numbers = [%q, %q]
    %s`, tc.commandType, serialA, serialB, tc.config))}},
			})

			bodies := commandBodies(s)
			if len(bodies) != 1 {
				t.Fatalf("expected exactly one POST /v1/mdmCommandExecutions, got %d", len(bodies))
			}
			commandParam := ""
			if tc.param != "" {
				commandParam = `,"commandParam":` + tc.param
			}
			assertBody(t, bodies[0], fmt.Sprintf(`{"data":{"type":"mdmCommandExecutions","attributes":{"commandType":%q,"channel":"DEVICE","targets":[{"serialNumber":%q},{"serialNumber":%q}]%s}}}`, tc.commandType, serialA, serialB, commandParam))
		})
	}
}

// TestMdmCommandExecutionAction_validation checks the per-command parameter rules at plan time; no command may reach Apple.
func TestMdmCommandExecutionAction_validation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		config string
		err    string
	}{
		{"lost mode needs message or phone number", `command_type = "ENABLE_LOST_MODE"
    serial_numbers = ["` + serialA + `"]
    footnote = "Reward offered"`, `ENABLE_LOST_MODE requires message, phone_number, or both`},
		{"lost mode with an empty message", `command_type = "ENABLE_LOST_MODE"
    serial_numbers = ["` + serialA + `"]
    message = ""`, `(?s)message.*string length must be at least 1`},
		{"lost mode with an empty phone number", `command_type = "ENABLE_LOST_MODE"
    serial_numbers = ["` + serialA + `"]
    phone_number = ""`, `(?s)phone_number.*string length must be at least 1`},
		{"recovery lock needs new password", `command_type = "SET_RECOVERY_LOCK"
    serial_numbers = ["` + serialB + `"]
    current_password = "old"`, `SET_RECOVERY_LOCK requires new_password`},
		{"firmware password needs new password", `command_type = "SET_FIRMWARE_PASSWORD"
    serial_numbers = ["` + serialB + `"]
    password = "x"`, `SET_FIRMWARE_PASSWORD requires new_password`},
		{"parameter for another command type", `command_type = "ERASE_DEVICE"
    serial_numbers = ["` + serialA + `"]
    message = "Erasing"`, `(?s)message applies only to DEVICE_LOCK and ENABLE_LOST_MODE`},
		{"password for lost mode", `command_type = "ENABLE_LOST_MODE"
    serial_numbers = ["` + serialA + `"]
    message = "Lost"
    new_password = "x"`, `(?s)new_password applies only to SET_RECOVERY_LOCK and SET_FIRMWARE_PASSWORD`},
		{"more than 100 serial numbers", `command_type = "PLAY_LOST_MODE_SOUND"
    serial_numbers = [for i in range(101) : format("SERIAL%04d", i)]`, `(?s)serial_numbers.*at most 100`},
		{"no serial numbers", `command_type = "PLAY_LOST_MODE_SOUND"
    serial_numbers = []`, `(?s)serial_numbers.*at least 1`},
		{"unknown command type", `command_type = "RESTART_DEVICE"
    serial_numbers = ["` + serialA + `"]`, `(?s)command_type.*value must be one of`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := seed(t)
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: acctest.ProviderFactories,
				Steps: []resource.TestStep{{
					Config:      triggerConfig("", "    "+tc.config),
					ExpectError: regexp.MustCompile(tc.err),
				}},
			})
			if n := len(commandBodies(s)); n != 0 {
				t.Errorf("an invalid configuration must not send a command, sent %d", n)
			}
		})
	}
}

func TestMdmCommandExecutionAction_deviceError(t *testing.T) {
	s := seed(t)
	s.SetCommandOutcome(serialB, "Error", fakeapple.CommandError{Description: "The device is not supervised.", Code: 12064, Domain: "MCMDMErrorDomain"})

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config: triggerConfig("", fmt.Sprintf(`    command_type   = "DEVICE_LOCK"
    serial_numbers = [%q, %q]`, serialA, serialB)),
			ExpectError: regexp.MustCompile(`(?s)Command Execution Failed.*` + serialB + `:\s+The\s+device\s+is\s+not\s+supervised\.\s+\(MCMDMErrorDomain\s+12064\)`),
		}},
	})
}

// TestMdmCommandExecutionAction_rejected covers a serial number Apple does not accept, such as a device that is not on Apple's built-in device management, next to one that acknowledges.
func TestMdmCommandExecutionAction_rejected(t *testing.T) {
	seed(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config: triggerConfig("", fmt.Sprintf(`    command_type   = "PLAY_LOST_MODE_SOUND"
    serial_numbers = [%q, "NOTMANAGED01"]`, serialA)),
			ExpectError: regexp.MustCompile(`(?s)Command Rejected.*1 of 2\s+device.*NOTMANAGED01.*built-in\s+device\s+management`),
		}},
	})
}

func TestMdmCommandExecutionAction_allRejected(t *testing.T) {
	s := seed(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config: triggerConfig("", `    command_type   = "PLAY_LOST_MODE_SOUND"
    serial_numbers = ["NOTMANAGED01"]`),
			ExpectError: regexp.MustCompile(`(?s)Command Rejected.*all 1\s+device`),
		}},
	})
	if n := s.CountRequests("GET", "/v1/mdmCommandExecutions/"); n != 0 {
		t.Errorf("with no device accepted there is nothing to wait for, but the action polled %d times", n)
	}
}

// TestMdmCommandExecutionAction_createFailed covers the create request failing: when Apple answers with an error nothing was sent, but when the request fails without an answer it may have reached Apple, and the message must not claim otherwise.
func TestMdmCommandExecutionAction_createFailed(t *testing.T) {
	config := triggerConfig("", fmt.Sprintf(`    command_type   = "PLAY_LOST_MODE_SOUND"
    serial_numbers = [%q]`, serialA))

	t.Run("Apple refuses", func(t *testing.T) {
		s := seed(t)
		s.FailNext("POST", "/v1/mdmCommandExecutions", http.StatusForbidden)
		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: acctest.ProviderFactories,
			Steps: []resource.TestStep{{
				Config:      config,
				ExpectError: regexp.MustCompile(`(?s)Command Execution Failed.*Apple\s+refused.*so\s+nothing\s+was\s+sent`),
			}},
		})
	})

	t.Run("no answer", func(t *testing.T) {
		s := seed(t)
		s.DropNext("POST", "/v1/mdmCommandExecutions")
		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: acctest.ProviderFactories,
			Steps: []resource.TestStep{{
				Config:      config,
				ExpectError: regexp.MustCompile(`(?s)Command Execution Failed.*without\s+an\s+answer\s+from\s+Apple.*may\s+still\s+have\s+reached\s+Apple.*axm_mdm_command_execution\s+data\s+source`),
			}},
		})
	})
}

func TestMdmCommandExecutionAction_timeout(t *testing.T) {
	s := seed(t)
	s.SetCommandOutcome(serialB, "Pending")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config: triggerConfig("", fmt.Sprintf(`    command_type   = "ENABLE_LOST_MODE"
    serial_numbers = [%q, %q]
    message        = "Lost"
    timeouts = {
      invoke = "1s"
    }`, serialA, serialB)),
			ExpectError: regexp.MustCompile(`(?s)Command Execution Timed Out.*` + serialB + `.*axm_mdm_command_execution\s+data\s+source`),
		}},
	})
	if got := s.CommandExecutions(); len(got) != 1 {
		t.Errorf("expected one execution, got %v", got)
	}
}

// TestMdmCommandExecutionAction_ephemeralPassword passes an ephemeral variable to a password parameter and serial numbers from a data source; the password reaches Apple and nothing else.
func TestMdmCommandExecutionAction_ephemeralPassword(t *testing.T) {
	s := seed(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config: triggerConfig(`
variable "recovery_password" {
  type      = string
  ephemeral = true
  default   = "ephemeral-recovery-secret"
}

data "axm_mdm_devices" "macs" {
  platform = "PLATFORM_MACOS"
}
`, `    command_type   = "SET_RECOVERY_LOCK"
    serial_numbers = [for d in data.axm_mdm_devices.macs.devices : d.serial_number]
    new_password   = var.recovery_password`),
		}},
	})

	got := s.CommandExecutions()
	if len(got) != 1 || !slices.Equal(got[0].SerialNumbers, []string{serialB}) || got[0].Params["newPassword"] != "ephemeral-recovery-secret" {
		t.Fatalf("expected SET_RECOVERY_LOCK for %s with the ephemeral password, got %#v", serialB, got)
	}
}

func TestMdmCommandExecutionAction_invoke(t *testing.T) {
	s := seed(t)

	out, err := acctest.InvokeAction(t, fmt.Sprintf(`
variable "firmware_password" {
  type      = string
  ephemeral = true
  default   = "invoke-firmware-secret"
}

action "axm_mdm_command_execution" "test" {
  config {
    command_type   = "SET_FIRMWARE_PASSWORD"
    serial_numbers = [%q]
    new_password   = var.firmware_password
  }
}
`, serialB), "action.axm_mdm_command_execution.test")
	if err != nil {
		t.Fatalf("terraform apply -invoke: %v\n%s", err, out)
	}
	got := s.CommandExecutions()
	if len(got) != 1 || got[0].CommandType != "SET_FIRMWARE_PASSWORD" || got[0].Params["newPassword"] != "invoke-firmware-secret" {
		t.Fatalf("expected one SET_FIRMWARE_PASSWORD execution, got %#v", got)
	}
	if strings.Contains(out, "invoke-firmware-secret") {
		t.Errorf("Terraform's output contains the password:\n%s", out)
	}
	if !regexp.MustCompile(`SET_FIRMWARE_PASSWORD acknowledged by all 1 device\(s\) \(execution ` + got[0].ID + `\)`).MatchString(out) {
		t.Errorf("expected the progress message in Terraform's output:\n%s", out)
	}
}

// TestMdmCommandExecutionAction_countsOmitted covers a 201 without devicesAccepted and devicesRejected: the action must poll rather than treat the missing counts as zero devices accepted, and name the serial numbers Apple's status leaves out as rejected.
func TestMdmCommandExecutionAction_countsOmitted(t *testing.T) {
	t.Run("all acknowledge", func(t *testing.T) {
		s := seed(t)
		s.SetCommandCountsOmitted(true)
		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: acctest.ProviderFactories,
			Steps: []resource.TestStep{{Config: triggerConfig("", fmt.Sprintf(`    command_type   = "PLAY_LOST_MODE_SOUND"
    serial_numbers = [%q, %q]`, serialA, serialB))}},
		})
		if n := s.CountRequests("GET", "/v1/mdmCommandExecutions/"); n == 0 {
			t.Errorf("expected the action to poll the execution")
		}
	})
	t.Run("one left out", func(t *testing.T) {
		s := seed(t)
		s.SetCommandCountsOmitted(true)
		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: acctest.ProviderFactories,
			Steps: []resource.TestStep{{
				Config: triggerConfig("", fmt.Sprintf(`    command_type   = "PLAY_LOST_MODE_SOUND"
    serial_numbers = [%q, "NOTMANAGED01"]`, serialA)),
				ExpectError: regexp.MustCompile(`(?s)Command Rejected.*1 of 2\s+device.*NOTMANAGED01`),
			}},
		})
	})
}
