// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package org_devices_test

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/neilmartin83/terraform-provider-axm/internal/acctest"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/org_devices"
)

func TestOrgDevicesDataSourceMetadata(t *testing.T) {
	ds := org_devices.NewOrgDevicesDataSource()
	resp := datasource.MetadataResponse{}
	ds.Metadata(context.Background(), datasource.MetadataRequest{ProviderTypeName: "axm"}, &resp)

	if resp.TypeName != "axm_org_devices" {
		t.Errorf("expected TypeName %q, got %q", "axm_org_devices", resp.TypeName)
	}
}

func TestOrgDevicesDataSourceSchema(t *testing.T) {
	ds := org_devices.NewOrgDevicesDataSource()
	resp := datasource.SchemaResponse{}
	ds.Schema(context.Background(), datasource.SchemaRequest{}, &resp)

	if resp.Schema.Description == "" {
		t.Error("expected non-empty schema Description")
	}

	idAttr, ok := resp.Schema.Attributes["id"]
	if !ok {
		t.Fatal("attribute 'id' not found")
	}
	if !idAttr.IsComputed() {
		t.Error("expected 'id' to be Computed")
	}

	devicesAttr, ok := resp.Schema.Attributes["devices"]
	if !ok {
		t.Fatal("attribute 'devices' not found")
	}
	listNested, ok := devicesAttr.(dsschema.ListNestedAttribute)
	if !ok {
		t.Fatal("expected 'devices' to be a ListNestedAttribute")
	}
	if !devicesAttr.IsComputed() {
		t.Error("expected 'devices' to be Computed")
	}

	nestedAttrs := listNested.NestedObject.Attributes
	allExpectedNested := []string{
		"id", "type", "serial_number", "added_to_org_date_time",
		"released_from_org_date_time", "updated_date_time", "device_model",
		"product_family", "product_type", "device_capacity", "part_number",
		"order_number", "color", "status", "order_date_time", "imei", "meid",
		"eid", "purchase_source_id", "purchase_source_type", "wifi_mac_address",
		"bluetooth_mac_address", "ethernet_mac_address",
		"is_mdm_migration_capable", "mdm_migration_status", "mdm_migration_deadline_date_time",
	}
	for _, name := range allExpectedNested {
		if _, ok := nestedAttrs[name]; !ok {
			t.Errorf("nested attribute %q not found in devices", name)
		}
	}

	for _, name := range []string{"releaser_entity_type", "releaser_id"} {
		if _, ok := nestedAttrs[name]; ok {
			t.Errorf("nested attribute %q must not exist: Apple does not return it", name)
		}
	}

	idAttr, ok = nestedAttrs["id"].(dsschema.StringAttribute)
	if !ok {
		t.Fatal("expected nested 'id' to be a StringAttribute")
	}
	if !idAttr.IsComputed() || idAttr.IsRequired() {
		t.Error("expected nested 'id' to be Computed, not Required: the data source fills it in")
	}

	listStringAttrs := []string{"imei", "meid", "ethernet_mac_address"}
	for _, name := range listStringAttrs {
		listAttr, ok := nestedAttrs[name].(dsschema.ListAttribute)
		if !ok {
			t.Errorf("expected %q to be a ListAttribute", name)
			continue
		}
		if listAttr.ElementType != types.StringType {
			t.Errorf("expected %q ElementType to be StringType", name)
		}
	}
}

func TestAccOrgDevicesDataSource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `data "axm_org_devices" "all" {}`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.axm_org_devices.all", "id"),
					resource.TestCheckResourceAttrSet("data.axm_org_devices.all", "devices.#"),
				),
			},
		},
	})
}
