// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package org_device_assigned_server_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/neilmartin83/terraform-provider-axm/internal/acctest"
	"github.com/neilmartin83/terraform-provider-axm/internal/fakeapple"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/org_device_assigned_server"
)

func dataSourceConfigFor(serial string) string {
	return fmt.Sprintf(`
data "axm_org_device_assigned_server" "test" {
  device_id = %q
}
`, serial)
}

func TestOrgDeviceAssignedServerDataSourceMetadata(t *testing.T) {
	ds := org_device_assigned_server.NewOrgDeviceAssignedServerDataSource()
	resp := datasource.MetadataResponse{}
	ds.Metadata(context.Background(), datasource.MetadataRequest{ProviderTypeName: "axm"}, &resp)

	if resp.TypeName != "axm_org_device_assigned_server" {
		t.Errorf("expected TypeName %q, got %q", "axm_org_device_assigned_server", resp.TypeName)
	}
}

func TestOrgDeviceAssignedServerDataSourceSchema(t *testing.T) {
	ds := org_device_assigned_server.NewOrgDeviceAssignedServerDataSource()
	resp := datasource.SchemaResponse{}
	ds.Schema(context.Background(), datasource.SchemaRequest{}, &resp)

	if resp.Schema.Description == "" {
		t.Error("expected non-empty schema Description")
	}

	deviceIDAttr, ok := resp.Schema.Attributes["device_id"]
	if !ok {
		t.Fatal("attribute 'device_id' not found")
	}
	if !deviceIDAttr.IsRequired() {
		t.Error("expected 'device_id' to be Required")
	}

	for _, name := range []string{"id", "mdm_server_id", "server_name", "server_type", "created_date_time", "updated_date_time"} {
		attr, ok := resp.Schema.Attributes[name]
		if !ok {
			t.Errorf("attribute %q not found", name)
			continue
		}
		if !attr.IsComputed() {
			t.Errorf("expected attribute %q to be Computed", name)
		}
	}
	if _, ok := resp.Schema.Attributes["server_id"]; ok {
		t.Error("attribute 'server_id' was renamed to 'mdm_server_id' and must not remain")
	}
}

func TestOrgDeviceAssignedServerDataSource_assigned(t *testing.T) {
	s := fakeapple.New(t)
	serverID := s.AddMdmServer("fleet")
	s.AddOrgDevice(serial1, "iPhone")
	s.SetAssigned(serial1, serverID)
	acctest.UseFake(t, s)

	const name = "data.axm_org_device_assigned_server.test"
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config: dataSourceConfigFor(serial1),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(name, tfjsonpath.New("id"), knownvalue.StringExact(serial1)),
				statecheck.ExpectKnownValue(name, tfjsonpath.New("mdm_server_id"), knownvalue.StringExact(serverID)),
				statecheck.ExpectKnownValue(name, tfjsonpath.New("server_name"), knownvalue.StringExact("fleet")),
				statecheck.ExpectKnownValue(name, tfjsonpath.New("server_type"), knownvalue.NotNull()),
			},
		}},
	})
}

// TestOrgDeviceAssignedServerDataSource_unassigned covers Apple answering 404 for a device with no assigned server: the data source reports null server fields instead of failing.
func TestOrgDeviceAssignedServerDataSource_unassigned(t *testing.T) {
	s := fakeapple.New(t)
	s.AddOrgDevice(serial1, "iPhone")
	acctest.UseFake(t, s)

	const name = "data.axm_org_device_assigned_server.test"
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config: dataSourceConfigFor(serial1),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(name, tfjsonpath.New("id"), knownvalue.StringExact(serial1)),
				statecheck.ExpectKnownValue(name, tfjsonpath.New("mdm_server_id"), knownvalue.Null()),
				statecheck.ExpectKnownValue(name, tfjsonpath.New("server_name"), knownvalue.Null()),
				statecheck.ExpectKnownValue(name, tfjsonpath.New("server_type"), knownvalue.Null()),
				statecheck.ExpectKnownValue(name, tfjsonpath.New("created_date_time"), knownvalue.Null()),
				statecheck.ExpectKnownValue(name, tfjsonpath.New("updated_date_time"), knownvalue.Null()),
			},
		}},
	})
}
