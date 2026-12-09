// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package mdm_server_test

import (
	"context"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/neilmartin83/terraform-provider-axm/internal/acctest"
	"github.com/neilmartin83/terraform-provider-axm/internal/fakeapple"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/mdm_server"
)

func TestMdmServerDataSourceMetadata(t *testing.T) {
	ds := mdm_server.NewMdmServerDataSource()
	resp := datasource.MetadataResponse{}
	ds.Metadata(context.Background(), datasource.MetadataRequest{ProviderTypeName: "axm"}, &resp)

	if resp.TypeName != "axm_mdm_server" {
		t.Errorf("expected TypeName %q, got %q", "axm_mdm_server", resp.TypeName)
	}
}

func TestMdmServerDataSourceSchema(t *testing.T) {
	ds := mdm_server.NewMdmServerDataSource()
	resp := datasource.SchemaResponse{}
	ds.Schema(context.Background(), datasource.SchemaRequest{}, &resp)

	if resp.Schema.Description == "" {
		t.Error("expected non-empty schema Description")
	}

	idAttr, ok := resp.Schema.Attributes["id"]
	if !ok {
		t.Fatal("attribute 'id' not found")
	}
	if !idAttr.IsRequired() {
		t.Error("expected 'id' to be Required")
	}

	computed := []string{"type", "server_name", "server_type", "status", "default_product_families", "last_connected_date_time", "last_connected_ip", "enable_mdm_disown_flag", "created_date_time", "updated_date_time"}
	for _, name := range computed {
		attr, ok := resp.Schema.Attributes[name]
		if !ok {
			t.Errorf("attribute %q not found", name)
			continue
		}
		if !attr.IsComputed() {
			t.Errorf("expected attribute %q to be Computed", name)
		}
	}
	if _, ok := resp.Schema.Attributes["allow_release"]; ok {
		t.Error("allow_release was renamed to enable_mdm_disown_flag and must be gone")
	}
	if _, ok := resp.Schema.Attributes["device_count"]; ok {
		t.Error("device_count must be gone: Apple rejects deviceCount, so it was always null")
	}
	if _, ok := resp.Schema.Attributes["default_product_families"].(schema.SetAttribute); !ok {
		t.Errorf("default_product_families must be a set like the resource's, got %T", resp.Schema.Attributes["default_product_families"])
	}
}

func TestMdmServerDataSource_defaultProductFamilies(t *testing.T) {
	s := fakeapple.New(t)
	id := s.AddMdmServer("Server", "MAC", "IPAD")
	empty := s.AddMdmServer("Empty")
	acctest.UseFake(t, s)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config: `
data "axm_mdm_server" "test" { id = "` + id + `" }
data "axm_mdm_server" "empty" { id = "` + empty + `" }
`,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("data.axm_mdm_server.test", tfjsonpath.New("default_product_families"), knownvalue.SetExact([]knownvalue.Check{knownvalue.StringExact("IPAD"), knownvalue.StringExact("MAC")})),
				statecheck.ExpectKnownValue("data.axm_mdm_server.empty", tfjsonpath.New("default_product_families"), knownvalue.SetSizeExact(0)),
			},
		}},
	})
}

func TestMdmServerDataSource_enableMdmDisownFlag(t *testing.T) {
	s := fakeapple.New(t)
	id := s.AddMdmServer("Server")
	acctest.UseFake(t, s)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config: `data "axm_mdm_server" "test" { id = "` + id + `" }`,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("data.axm_mdm_server.test", tfjsonpath.New("enable_mdm_disown_flag"), knownvalue.Bool(true)),
			},
		}},
	})
}

func TestAccMdmServerDataSource(t *testing.T) {
	serverID := os.Getenv("AXM_TEST_SERVER_ID")
	if serverID == "" {
		t.Skip("AXM_TEST_SERVER_ID must be set for acceptance tests")
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `data "axm_mdm_server" "test" {
					id = "` + serverID + `"
				}`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.axm_mdm_server.test", "id", serverID),
					resource.TestCheckResourceAttrSet("data.axm_mdm_server.test", "server_name"),
					resource.TestCheckResourceAttrSet("data.axm_mdm_server.test", "server_type"),
					resource.TestCheckResourceAttrSet("data.axm_mdm_server.test", "created_date_time"),
					resource.TestCheckResourceAttrSet("data.axm_mdm_server.test", "updated_date_time"),
				),
			},
		},
	})
}
