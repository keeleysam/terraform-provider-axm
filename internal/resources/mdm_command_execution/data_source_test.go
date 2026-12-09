// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package mdm_command_execution_test

import (
	"context"
	"fmt"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/neilmartin83/terraform-provider-axm/internal/acctest"
	"github.com/neilmartin83/terraform-provider-axm/internal/fakeapple"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/mdm_command_execution"
)

const name = "data.axm_mdm_command_execution.test"

func config(id string) string {
	return fmt.Sprintf(`
data "axm_mdm_command_execution" "test" {
  id = %q
}
`, id)
}

func TestMdmCommandExecutionDataSourceMetadata(t *testing.T) {
	ds := mdm_command_execution.NewMdmCommandExecutionDataSource()
	resp := datasource.MetadataResponse{}
	ds.Metadata(context.Background(), datasource.MetadataRequest{ProviderTypeName: "axm"}, &resp)
	if resp.TypeName != "axm_mdm_command_execution" {
		t.Errorf("expected axm_mdm_command_execution, got %q", resp.TypeName)
	}
}

func TestMdmCommandExecutionDataSourceSchema(t *testing.T) {
	ds := mdm_command_execution.NewMdmCommandExecutionDataSource()
	resp := datasource.SchemaResponse{}
	ds.Schema(context.Background(), datasource.SchemaRequest{}, &resp)
	if !resp.Schema.Attributes["id"].IsRequired() {
		t.Error("expected 'id' to be Required")
	}
	for _, attr := range []string{"command_type", "channel", "created_date_time", "devices_accepted", "devices_rejected", "error", "status_summary", "per_device_status"} {
		a, ok := resp.Schema.Attributes[attr]
		if !ok {
			t.Errorf("attribute %q not found", attr)
		} else if !a.IsComputed() {
			t.Errorf("expected attribute %q to be Computed", attr)
		}
	}
}

// TestMdmCommandExecutionDataSource_results reads the execution from Apple's documentation example: one device acknowledged, one failed with an error chain.
func TestMdmCommandExecutionDataSource_results(t *testing.T) {
	s := fakeapple.New(t)
	id := s.AddMdmCommandExecution(fakeapple.CommandExecutionSeed{
		CommandType:     "DEVICE_LOCK",
		Channel:         "DEVICE",
		CreatedDateTime: "2026-09-15T14:30:00Z",
		Devices: []fakeapple.CommandDevice{
			{Serial: "DNQG1234ABCD", Status: "Acknowledged", RespondedAt: "2026-09-15T14:31:12Z"},
			{Serial: "FVFX5678EFGH", Status: "Error", RespondedAt: "2026-09-15T14:31:45Z", Errors: []fakeapple.CommandError{
				{Description: "The device is not supervised.", Code: 12064, Domain: "MCMDMErrorDomain"},
			}},
			{Serial: "PENDING0001", Status: "Pending"},
		},
	})
	acctest.UseFake(t, s)

	device := func(i int, attr string) tfjsonpath.Path {
		return tfjsonpath.New("per_device_status").AtSliceIndex(i).AtMapKey(attr)
	}
	summary := func(attr string) tfjsonpath.Path { return tfjsonpath.New("status_summary").AtMapKey(attr) }
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config: config(id),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(name, tfjsonpath.New("id"), knownvalue.StringExact(id)),
				statecheck.ExpectKnownValue(name, tfjsonpath.New("command_type"), knownvalue.StringExact("DEVICE_LOCK")),
				statecheck.ExpectKnownValue(name, tfjsonpath.New("channel"), knownvalue.StringExact("DEVICE")),
				statecheck.ExpectKnownValue(name, tfjsonpath.New("created_date_time"), knownvalue.StringExact("2026-09-15T14:30:00Z")),
				statecheck.ExpectKnownValue(name, tfjsonpath.New("devices_accepted"), knownvalue.Null()),
				statecheck.ExpectKnownValue(name, tfjsonpath.New("devices_rejected"), knownvalue.Null()),
				statecheck.ExpectKnownValue(name, tfjsonpath.New("error"), knownvalue.Null()),
				statecheck.ExpectKnownValue(name, summary("total"), knownvalue.Int64Exact(3)),
				statecheck.ExpectKnownValue(name, summary("pending"), knownvalue.Int64Exact(1)),
				statecheck.ExpectKnownValue(name, summary("acknowledged"), knownvalue.Int64Exact(1)),
				statecheck.ExpectKnownValue(name, summary("error"), knownvalue.Int64Exact(1)),
				statecheck.ExpectKnownValue(name, device(0, "serial_number"), knownvalue.StringExact("DNQG1234ABCD")),
				statecheck.ExpectKnownValue(name, device(0, "status"), knownvalue.StringExact("Acknowledged")),
				statecheck.ExpectKnownValue(name, device(0, "responded_at_date_time"), knownvalue.StringExact("2026-09-15T14:31:12Z")),
				statecheck.ExpectKnownValue(name, device(0, "error_chain"), knownvalue.ListSizeExact(0)),
				statecheck.ExpectKnownValue(name, device(1, "status"), knownvalue.StringExact("Error")),
				statecheck.ExpectKnownValue(name, device(1, "error_chain"), knownvalue.ListExact([]knownvalue.Check{
					knownvalue.ObjectExact(map[string]knownvalue.Check{
						"localized_description": knownvalue.StringExact("The device is not supervised."),
						"error_code":            knownvalue.Int64Exact(12064),
						"error_domain":          knownvalue.StringExact("MCMDMErrorDomain"),
					}),
				})),
				statecheck.ExpectKnownValue(name, device(2, "status"), knownvalue.StringExact("Pending")),
				statecheck.ExpectKnownValue(name, device(2, "responded_at_date_time"), knownvalue.Null()),
			},
		}},
	})
}

func TestMdmCommandExecutionDataSource_executionError(t *testing.T) {
	s := fakeapple.New(t)
	id := s.AddMdmCommandExecution(fakeapple.CommandExecutionSeed{CommandType: "ERASE_DEVICE", Channel: "DEVICE", Error: "The command could not be queued."})
	acctest.UseFake(t, s)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config: config(id),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(name, tfjsonpath.New("error"), knownvalue.StringExact("The command could not be queued.")),
				statecheck.ExpectKnownValue(name, tfjsonpath.New("per_device_status"), knownvalue.ListSizeExact(0)),
			},
		}},
	})
}

func TestMdmCommandExecutionDataSource_unknownID(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config:      config("NOSUCHEXECUTION"),
			ExpectError: regexp.MustCompile(`(?s)Command Execution Not Found.*NOSUCHEXECUTION`),
		}},
	})
}
