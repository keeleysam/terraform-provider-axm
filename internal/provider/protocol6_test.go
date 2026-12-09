// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package provider_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/neilmartin83/terraform-provider-axm/internal/provider"
)

// validateCommandConfig sends ValidateActionConfig for axm_mdm_command_execution with the given attributes set and every other attribute null, and returns the diagnostic summaries and details.
func validateCommandConfig(t *testing.T, set map[string]tftypes.Value) []string {
	t.Helper()
	return validateCommandConfigWith(t, provider.NewProtocol6("test")().(tfprotov6.ProviderServerWithActions), set)
}

func validateCommandConfigWith(t *testing.T, server tfprotov6.ProviderServerWithActions, set map[string]tftypes.Value) []string {
	t.Helper()
	ctx := context.Background()

	schemaResp, err := server.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatal(err)
	}
	objectType := schemaResp.ActionSchemas["axm_mdm_command_execution"].Schema.ValueType().(tftypes.Object)
	values := map[string]tftypes.Value{}
	for name, typ := range objectType.AttributeTypes {
		values[name] = tftypes.NewValue(typ, nil)
	}
	for name, v := range set {
		values[name] = v
	}
	config, err := tfprotov6.NewDynamicValue(objectType, tftypes.NewValue(objectType, values))
	if err != nil {
		t.Fatal(err)
	}

	resp, err := server.ValidateActionConfig(ctx, &tfprotov6.ValidateActionConfigRequest{ActionType: "axm_mdm_command_execution", Config: &config})
	if err != nil {
		t.Fatal(err)
	}
	var diags []string
	for _, d := range resp.Diagnostics {
		diags = append(diags, d.Summary+": "+d.Detail)
	}
	return diags
}

func serials(s ...string) tftypes.Value {
	var elems []tftypes.Value
	for _, v := range s {
		elems = append(elems, tftypes.NewValue(tftypes.String, v))
	}
	return tftypes.NewValue(tftypes.Set{ElementType: tftypes.String}, elems)
}

// TestNewProtocol6AllowsWriteOnlyActionAttributes covers the workaround for terraform-plugin-framework issue 1334: the framework refuses any value in a write-only action attribute, although Terraform 1.14 sends ephemeral values to exactly those attributes. Other validation diagnostics must still come through.
func TestNewProtocol6AllowsWriteOnlyActionAttributes(t *testing.T) {
	diags := validateCommandConfig(t, map[string]tftypes.Value{
		"command_type":   tftypes.NewValue(tftypes.String, "SET_RECOVERY_LOCK"),
		"serial_numbers": serials("DNQG1234ABCD"),
		"new_password":   tftypes.NewValue(tftypes.String, "secret"),
	})
	if len(diags) != 0 {
		t.Errorf("expected no diagnostics for a write-only password, got %v", diags)
	}

	diags = validateCommandConfig(t, map[string]tftypes.Value{
		"command_type":   tftypes.NewValue(tftypes.String, "ERASE_DEVICE"),
		"serial_numbers": serials("DNQG1234ABCD"),
		"new_password":   tftypes.NewValue(tftypes.String, "secret"),
	})
	if len(diags) != 1 || !strings.Contains(diags[0], "new_password applies only to SET_RECOVERY_LOCK and SET_FIRMWARE_PASSWORD") {
		t.Errorf("expected only the action's own validation error, got %v", diags)
	}
	for _, d := range diags {
		if strings.Contains(d, "secret") {
			t.Errorf("a diagnostic contains the password: %q", d)
		}
	}
}

// TestFrameworkStillRejectsWriteOnlyActionAttributes is a canary for terraform-plugin-framework issue 1334. It fails once the framework itself stops rejecting write-only action attributes; then delete writeOnlyActionsServer, serve providerserver.NewProtocol6 directly, and delete this test.
func TestFrameworkStillRejectsWriteOnlyActionAttributes(t *testing.T) {
	raw := providerserver.NewProtocol6(provider.New("test")())().(tfprotov6.ProviderServerWithActions)
	diags := validateCommandConfigWith(t, raw, map[string]tftypes.Value{
		"command_type":   tftypes.NewValue(tftypes.String, "SET_RECOVERY_LOCK"),
		"serial_numbers": serials("DNQG1234ABCD"),
		"new_password":   tftypes.NewValue(tftypes.String, "secret"),
	})
	if len(diags) != 1 || !strings.HasPrefix(diags[0], "WriteOnly Attribute Not Allowed: The resource contains a non-null value for WriteOnly attribute new_password") {
		t.Fatalf("the framework no longer reports write-only action attributes (issue 1334 fixed?); remove the workaround in protocol6.go. Diagnostics: %v", diags)
	}
}

// TestNewProtocol6KeepsSchemaErrors sends a configuration that draws both the dropped write-only diagnostic and a schema validation error in the same response; the schema error must survive.
func TestNewProtocol6KeepsSchemaErrors(t *testing.T) {
	var many []string
	for i := range 101 {
		many = append(many, fmt.Sprintf("SERIAL%04d", i))
	}
	diags := validateCommandConfig(t, map[string]tftypes.Value{
		"command_type":   tftypes.NewValue(tftypes.String, "SET_RECOVERY_LOCK"),
		"serial_numbers": serials(many...),
		"new_password":   tftypes.NewValue(tftypes.String, "secret"),
	})
	if len(diags) != 1 || !strings.Contains(diags[0], "at most 100") {
		t.Errorf("expected only the serial_numbers size error, got %v", diags)
	}

	diags = validateCommandConfig(t, map[string]tftypes.Value{
		"command_type":   tftypes.NewValue(tftypes.String, "REBOOT"),
		"serial_numbers": serials("DNQG1234ABCD"),
		"new_password":   tftypes.NewValue(tftypes.String, "secret"),
	})
	if len(diags) != 1 || !strings.Contains(diags[0], "value must be one of") {
		t.Errorf("expected only the command_type error, got %v", diags)
	}
}
