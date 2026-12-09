// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package mdm_server_devices_test

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/neilmartin83/terraform-provider-axm/internal/acctest"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/mdm_server_devices"
)

func TestMdmServerDevicesDataSourceMetadata(t *testing.T) {
	ds := mdm_server_devices.NewMdmServerDevicesDataSource()
	resp := datasource.MetadataResponse{}
	ds.Metadata(context.Background(), datasource.MetadataRequest{ProviderTypeName: "axm"}, &resp)

	if resp.TypeName != "axm_mdm_server_devices" {
		t.Errorf("expected TypeName %q, got %q", "axm_mdm_server_devices", resp.TypeName)
	}
}

func TestMdmServerDevicesDataSourceSchema(t *testing.T) {
	ds := mdm_server_devices.NewMdmServerDevicesDataSource()
	resp := datasource.SchemaResponse{}
	ds.Schema(context.Background(), datasource.SchemaRequest{}, &resp)

	if resp.Schema.Description == "" {
		t.Error("expected non-empty schema Description")
	}

	mdmServerIDAttr, ok := resp.Schema.Attributes["mdm_server_id"]
	if !ok {
		t.Fatal("attribute 'mdm_server_id' not found")
	}
	if !mdmServerIDAttr.IsRequired() {
		t.Error("expected 'mdm_server_id' to be Required")
	}

	if _, ok := resp.Schema.Attributes["server_id"]; ok {
		t.Error("attribute 'server_id' was renamed to 'mdm_server_id' and must not remain")
	}

	idAttr, ok := resp.Schema.Attributes["id"]
	if !ok {
		t.Fatal("attribute 'id' not found")
	}
	if !idAttr.IsComputed() {
		t.Error("expected 'id' to be Computed")
	}

	snAttr, ok := resp.Schema.Attributes["serial_numbers"]
	if !ok {
		t.Fatal("attribute 'serial_numbers' not found")
	}
	listAttr, ok := snAttr.(dsschema.ListAttribute)
	if !ok {
		t.Fatal("expected 'serial_numbers' to be a ListAttribute")
	}
	if listAttr.ElementType != types.StringType {
		t.Error("expected 'serial_numbers' ElementType to be StringType")
	}
	if !snAttr.IsComputed() {
		t.Error("expected 'serial_numbers' to be Computed")
	}
}

func TestAccMdmServerDevicesDataSource(t *testing.T) {
	serverID := os.Getenv("AXM_TEST_SERVER_ID")
	if serverID == "" {
		t.Skip("AXM_TEST_SERVER_ID must be set for this test")
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
					data "axm_mdm_server_devices" "test" {
						mdm_server_id = %q
					}
				`, serverID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.axm_mdm_server_devices.test", "id", serverID),
					resource.TestCheckResourceAttrSet("data.axm_mdm_server_devices.test", "serial_numbers.#"),
				),
			},
		},
	})
}
