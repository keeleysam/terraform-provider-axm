// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package mdm_servers_test

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/neilmartin83/terraform-provider-axm/internal/acctest"
	"github.com/neilmartin83/terraform-provider-axm/internal/fakeapple"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/mdm_servers"
)

func TestMdmServersDataSourceMetadata(t *testing.T) {
	ds := mdm_servers.NewMdmServersDataSource()
	resp := datasource.MetadataResponse{}
	ds.Metadata(context.Background(), datasource.MetadataRequest{ProviderTypeName: "axm"}, &resp)

	if resp.TypeName != "axm_mdm_servers" {
		t.Errorf("expected TypeName %q, got %q", "axm_mdm_servers", resp.TypeName)
	}
}

func TestMdmServersDataSourceSchema(t *testing.T) {
	ds := mdm_servers.NewMdmServersDataSource()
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

	serversAttr, ok := resp.Schema.Attributes["servers"]
	if !ok {
		t.Fatal("attribute 'servers' not found")
	}
	listNested, ok := serversAttr.(dsschema.ListNestedAttribute)
	if !ok {
		t.Fatal("expected 'servers' to be a ListNestedAttribute")
	}

	expectedNested := []string{
		"id", "type", "server_name", "server_type", "status", "default_product_families", "enable_mdm_disown_flag",
		"last_connected_date_time", "last_connected_ip", "created_date_time", "updated_date_time",
	}
	nestedAttrs := listNested.NestedObject.Attributes
	for _, name := range expectedNested {
		attr, ok := nestedAttrs[name]
		if !ok {
			t.Errorf("nested attribute %q not found in servers", name)
			continue
		}
		if !attr.IsComputed() {
			t.Errorf("expected nested attribute %q to be Computed", name)
		}
	}

	if len(nestedAttrs) != len(expectedNested) {
		t.Errorf("expected %d nested attributes in servers, got %d", len(expectedNested), len(nestedAttrs))
	}
	if _, ok := nestedAttrs["default_product_families"].(dsschema.SetAttribute); !ok {
		t.Errorf("default_product_families must be a set like axm_mdm_server's, got %T", nestedAttrs["default_product_families"])
	}
}

func TestAccMdmServersDataSource(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `data "axm_mdm_servers" "all" {}`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("data.axm_mdm_servers.all", "id"),
					resource.TestCheckResourceAttrSet("data.axm_mdm_servers.all", "servers.#"),
				),
			},
		},
	})
}

// TestMdmServersDataSource_allAttributes checks that the fields the data source used to omit are populated: status, default_product_families, enable_mdm_disown_flag and last_connected_*, including null for a server that has never connected.
func TestMdmServersDataSource_allAttributes(t *testing.T) {
	s := fakeapple.New(t)
	connected := s.AddMdmServer("Connected", "MAC", "IPHONE")
	s.SetMdmServerLastConnected(connected, "2026-11-30T10:11:12.000Z", "203.0.113.7")
	s.AddMdmServer("Idle")
	acctest.UseFake(t, s)

	const name = "data.axm_mdm_servers.all"
	server := func(i int, attr string) tfjsonpath.Path {
		return tfjsonpath.New("servers").AtSliceIndex(i).AtMapKey(attr)
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config: `data "axm_mdm_servers" "all" {}`,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(name, server(0, "server_name"), knownvalue.StringExact("Connected")),
				statecheck.ExpectKnownValue(name, server(0, "status"), knownvalue.StringExact("ACTIVE")),
				statecheck.ExpectKnownValue(name, server(0, "default_product_families"), knownvalue.SetExact([]knownvalue.Check{
					knownvalue.StringExact("IPHONE"), knownvalue.StringExact("MAC"),
				})),
				statecheck.ExpectKnownValue(name, server(0, "enable_mdm_disown_flag"), knownvalue.Bool(true)),
				statecheck.ExpectKnownValue(name, server(0, "last_connected_date_time"), knownvalue.StringExact("2026-11-30T10:11:12.000Z")),
				statecheck.ExpectKnownValue(name, server(0, "last_connected_ip"), knownvalue.StringExact("203.0.113.7")),
				statecheck.ExpectKnownValue(name, server(1, "server_name"), knownvalue.StringExact("Idle")),
				statecheck.ExpectKnownValue(name, server(1, "default_product_families"), knownvalue.SetSizeExact(0)),
				statecheck.ExpectKnownValue(name, server(1, "last_connected_date_time"), knownvalue.Null()),
				statecheck.ExpectKnownValue(name, server(1, "last_connected_ip"), knownvalue.Null()),
			},
		}},
	})
}
