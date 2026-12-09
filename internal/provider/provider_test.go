// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package provider_test

import (
	"context"
	"slices"
	"sort"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	tfprovider "github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	tfresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/neilmartin83/terraform-provider-axm/internal/acctest"
	"github.com/neilmartin83/terraform-provider-axm/internal/provider"
)

func TestProviderMetadata(t *testing.T) {
	p := provider.New("1.2.3")()
	resp := tfprovider.MetadataResponse{}
	p.Metadata(context.Background(), tfprovider.MetadataRequest{}, &resp)

	if resp.TypeName != "axm" {
		t.Errorf("expected TypeName %q, got %q", "axm", resp.TypeName)
	}
	if resp.Version != "1.2.3" {
		t.Errorf("expected Version %q, got %q", "1.2.3", resp.Version)
	}
}

func TestProviderSchema(t *testing.T) {
	p := provider.New("test")()
	resp := tfprovider.SchemaResponse{}
	p.Schema(context.Background(), tfprovider.SchemaRequest{}, &resp)

	if resp.Schema.Description == "" {
		t.Error("expected non-empty schema Description")
	}

	tests := []struct {
		name      string
		sensitive bool
	}{
		{"team_id", false},
		{"client_id", false},
		{"key_id", false},
		{"private_key", true},
		{"scope", false},
		{"max_requests_per_second", false},
		{"access_token", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			attr, ok := resp.Schema.Attributes[tt.name]
			if !ok {
				t.Fatalf("attribute %q not found in schema", tt.name)
			}
			if !attr.IsOptional() {
				t.Errorf("expected attribute %q to be Optional", tt.name)
			}
			if attr.IsRequired() {
				t.Errorf("expected attribute %q to not be Required", tt.name)
			}
			if attr.IsComputed() {
				t.Errorf("expected attribute %q to not be Computed", tt.name)
			}
			if attr.IsSensitive() != tt.sensitive {
				t.Errorf("expected attribute %q Sensitive=%v, got %v", tt.name, tt.sensitive, attr.IsSensitive())
			}
		})
	}
}

func TestProviderSchema_ScopeHasValidator(t *testing.T) {
	p := provider.New("test")()
	resp := tfprovider.SchemaResponse{}
	p.Schema(context.Background(), tfprovider.SchemaRequest{}, &resp)

	attr, ok := resp.Schema.Attributes["scope"]
	if !ok {
		t.Fatal("scope attribute not found")
	}

	stringAttr, ok := attr.(schema.StringAttribute)
	if !ok {
		t.Fatal("scope attribute is not a StringAttribute")
	}
	if len(stringAttr.Validators) == 0 {
		t.Error("expected scope attribute to have at least one validator")
	}
}

func TestProviderResources(t *testing.T) {
	p := provider.New("test")()
	ctx := context.Background()
	resources := p.Resources(ctx)

	if len(resources) != 5 {
		t.Fatalf("expected 5 resources, got %d", len(resources))
	}

	var got []string
	for _, factory := range resources {
		r := factory()
		resp := tfresource.MetadataResponse{}
		r.Metadata(ctx, tfresource.MetadataRequest{ProviderTypeName: "axm"}, &resp)
		got = append(got, resp.TypeName)
	}

	expected := []string{
		"axm_blueprint",
		"axm_configuration",
		"axm_mdm_server",
		"axm_org_device_assigned_server",
		"axm_webhook",
	}

	sort.Strings(got)
	for i := range expected {
		if got[i] != expected[i] {
			t.Errorf("resource[%d]: expected %q, got %q", i, expected[i], got[i])
		}
	}
}

// TestDataSourceNames pins the data source type names to the 2.0 list: the old 1.x names are gone, renamed to Apple's API names.
func TestDataSourceNames(t *testing.T) {
	p := provider.New("test")()
	ctx := context.Background()
	dataSources := p.DataSources(ctx)

	expected := []string{
		"axm_app",
		"axm_apps",
		"axm_audit_events",
		"axm_blueprint",
		"axm_blueprints",
		"axm_configuration",
		"axm_configurations",
		"axm_mdm_command_execution",
		"axm_mdm_device",
		"axm_mdm_devices",
		"axm_mdm_server",
		"axm_mdm_server_devices",
		"axm_mdm_servers",
		"axm_org_device",
		"axm_org_device_activation_lock_status",
		"axm_org_device_activity",
		"axm_org_device_applecare_coverage",
		"axm_org_device_assigned_server",
		"axm_org_devices",
		"axm_organizational_unit",
		"axm_organizational_units",
		"axm_package",
		"axm_packages",
		"axm_user",
		"axm_user_group",
		"axm_user_groups",
		"axm_users",
		"axm_webhook",
		"axm_webhook_deliveries",
		"axm_webhooks",
	}

	var got []string
	for _, factory := range dataSources {
		ds := factory()
		resp := datasource.MetadataResponse{}
		ds.Metadata(ctx, datasource.MetadataRequest{ProviderTypeName: "axm"}, &resp)
		got = append(got, resp.TypeName)
	}

	sort.Strings(got)
	if !slices.Equal(got, expected) {
		t.Errorf("data source type names differ from the 2.0 list\ngot:  %v\nwant: %v", got, expected)
	}
}

func TestProviderListResources(t *testing.T) {
	p := provider.New("test")()
	ctx := context.Background()

	plr, ok := p.(tfprovider.ProviderWithListResources)
	if !ok {
		t.Fatal("provider does not implement ProviderWithListResources")
	}

	listResources := plr.ListResources(ctx)
	if len(listResources) != 4 {
		t.Fatalf("expected 4 list resources, got %d", len(listResources))
	}

	var got []string
	for _, factory := range listResources {
		lr := factory()
		resp := tfresource.MetadataResponse{}
		lr.Metadata(ctx, tfresource.MetadataRequest{ProviderTypeName: "axm"}, &resp)
		got = append(got, resp.TypeName)
	}

	expected := []string{
		"axm_blueprint",
		"axm_configuration",
		"axm_mdm_server",
		"axm_webhook",
	}

	sort.Strings(got)
	for i := range expected {
		if got[i] != expected[i] {
			t.Errorf("list resource[%d]: expected %q, got %q", i, expected[i], got[i])
		}
	}
}

func TestAccProviderConfiguresSuccessfully(t *testing.T) {
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: `
					data "axm_mdm_servers" "test" {}
				`,
				Check: resource.TestCheckResourceAttrSet("data.axm_mdm_servers.test", "id"),
			},
		},
	})
}
