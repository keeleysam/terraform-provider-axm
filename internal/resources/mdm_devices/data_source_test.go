// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package mdm_devices_test

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/neilmartin83/terraform-provider-axm/internal/acctest"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/mdm_devices"
)

func TestMdmDevicesDataSourceMetadata(t *testing.T) {
	ds := mdm_devices.NewMdmDevicesDataSource()
	resp := datasource.MetadataResponse{}
	ds.Metadata(context.Background(), datasource.MetadataRequest{ProviderTypeName: "axm"}, &resp)

	if resp.TypeName != "axm_mdm_devices" {
		t.Errorf("expected TypeName %q, got %q", "axm_mdm_devices", resp.TypeName)
	}
}

func TestMdmDevicesDataSourceSchema(t *testing.T) {
	ds := mdm_devices.NewMdmDevicesDataSource()
	resp := datasource.SchemaResponse{}
	ds.Schema(context.Background(), datasource.SchemaRequest{}, &resp)

	if resp.Schema.Description == "" {
		t.Error("expected non-empty schema Description")
	}

	devicesAttr, ok := resp.Schema.Attributes["devices"]
	if !ok {
		t.Fatal("expected 'devices' attribute")
	}
	listAttr, ok := devicesAttr.(dsschema.ListNestedAttribute)
	if !ok {
		t.Fatal("expected 'devices' to be ListNestedAttribute")
	}

	expectedNestedAttrs := []string{
		"id", "type", "device_name", "enrolled_user_id", "product_family", "serial_number",
		"model", "device_capacity", "installed_app_count",
	}
	for _, name := range expectedNestedAttrs {
		attr, ok := listAttr.NestedObject.Attributes[name]
		if !ok {
			t.Errorf("nested attribute %q not found in devices", name)
			continue
		}
		if !attr.IsComputed() && name != "id" {
			t.Errorf("expected nested attribute %q to be Computed", name)
		}
	}
}

func TestMdmDevicesDataSource_ListAttributes(t *testing.T) {
	ds := mdm_devices.NewMdmDevicesDataSource()
	resp := datasource.SchemaResponse{}
	ds.Schema(context.Background(), datasource.SchemaRequest{}, &resp)

	if resp.Schema.Description == "" {
		t.Error("expected non-empty schema Description")
	}

	devicesAttr, ok := resp.Schema.Attributes["devices"]
	if !ok {
		t.Fatal("expected 'devices' attribute")
	}
	listAttr, ok := devicesAttr.(dsschema.ListNestedAttribute)
	if !ok {
		t.Fatal("expected 'devices' to be ListNestedAttribute")
	}

	for name, attr := range listAttr.NestedObject.Attributes {
		if name == "installed_app_count" {
			if _, ok := attr.(dsschema.Int64Attribute); !ok {
				t.Errorf("expected nested attribute %q to be Int64Attribute", name)
			}
			continue
		}
		if _, ok := attr.(dsschema.StringAttribute); !ok {
			t.Errorf("expected nested attribute %q to be StringAttribute", name)
		}
	}
}

func TestAccMdmDevicesDataSource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `data "axm_mdm_devices" "all" {}`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.axm_mdm_devices.all", "id"),
				),
			},
		},
	})
}
