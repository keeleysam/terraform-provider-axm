// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package provider_test

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/neilmartin83/terraform-provider-axm/internal/acctest"
	"github.com/neilmartin83/terraform-provider-axm/internal/fakeapple"
)

const accessTokenTestConfig = `data "axm_device_management_services" "all" {}`

// unsetKeyCredentials clears the key credentials acctest.UseFake sets, leaving only what the test supplies.
func unsetKeyCredentials(t *testing.T) {
	t.Helper()
	for _, name := range []string{"AXM_CLIENT_ID", "AXM_KEY_ID", "AXM_PRIVATE_KEY"} {
		t.Setenv(name, "")
	}
}

func TestAccessTokenUsedWithoutTokenRequest(t *testing.T) {
	s := fakeapple.New(t)
	s.AddMdmServer("fleet")
	acctest.UseFake(t, s)
	unsetKeyCredentials(t)
	t.Setenv("AXM_ACCESS_TOKEN", s.IssueToken())

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config: accessTokenTestConfig,
			Check:  resource.TestCheckResourceAttr("data.axm_device_management_services.all", "servers.#", "1"),
		}},
	})

	if n := s.TokenRequests(); n != 0 {
		t.Errorf("token requests = %d, want 0 with a supplied access token", n)
	}
}

/*
TestAccessTokenRejectedFallsBackToKey drives one provider instance through the plugin protocol (configure, then read a data source) instead of a Terraform run, because Terraform configures the provider several times per test step and each configured client falls back on its own.
*/
func TestAccessTokenRejectedFallsBackToKey(t *testing.T) {
	s := fakeapple.New(t)
	s.AddMdmServer("fleet")
	acctest.UseFake(t, s)
	t.Setenv("AXM_ACCESS_TOKEN", "expired-token-the-fake-never-issued")

	ctx := context.Background()
	server, err := acctest.ProviderFactories["axm"]()
	if err != nil {
		t.Fatalf("provider factory: %v", err)
	}
	schemas, err := server.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{})
	if err != nil {
		t.Fatalf("GetProviderSchema: %v", err)
	}

	configured, err := server.ConfigureProvider(ctx, &tfprotov6.ConfigureProviderRequest{
		TerraformVersion: "1.14.0",
		Config:           nullConfig(t, schemas.Provider),
	})
	if err != nil {
		t.Fatalf("ConfigureProvider: %v", err)
	}
	failOnErrorDiagnostics(t, "ConfigureProvider", configured.Diagnostics)

	const typeName = "axm_device_management_services"
	read, err := server.ReadDataSource(ctx, &tfprotov6.ReadDataSourceRequest{
		TypeName: typeName,
		Config:   nullConfig(t, schemas.DataSourceSchemas[typeName]),
	})
	if err != nil {
		t.Fatalf("ReadDataSource: %v", err)
	}
	failOnErrorDiagnostics(t, "ReadDataSource", read.Diagnostics)

	if n := s.TokenRequests(); n != 1 {
		t.Errorf("token requests = %d, want 1 after the supplied token was rejected", n)
	}
	if n := s.CountRequests(http.MethodGet, "/v1/mdmServers"); n != 2 {
		t.Errorf("MDM server list requests = %d, want 2 (rejected, then retried with the fetched token)", n)
	}
}

// nullConfig is a configuration for schema with every attribute null.
func nullConfig(t *testing.T, schema *tfprotov6.Schema) *tfprotov6.DynamicValue {
	t.Helper()
	if schema == nil {
		t.Fatal("schema not found")
	}
	objType, ok := schema.ValueType().(tftypes.Object)
	if !ok {
		t.Fatalf("schema value type is %T, want tftypes.Object", schema.ValueType())
	}
	attrs := make(map[string]tftypes.Value, len(objType.AttributeTypes))
	for name, typ := range objType.AttributeTypes {
		attrs[name] = tftypes.NewValue(typ, nil)
	}
	v, err := tfprotov6.NewDynamicValue(objType, tftypes.NewValue(objType, attrs))
	if err != nil {
		t.Fatalf("NewDynamicValue: %v", err)
	}
	return &v
}

func failOnErrorDiagnostics(t *testing.T, call string, diags []*tfprotov6.Diagnostic) {
	t.Helper()
	for _, d := range diags {
		if d.Severity == tfprotov6.DiagnosticSeverityError {
			t.Fatalf("%s: %s: %s", call, d.Summary, d.Detail)
		}
	}
}

func TestAccessTokenRejectedWithoutKeyErrors(t *testing.T) {
	s := fakeapple.New(t)
	s.AddMdmServer("fleet")
	acctest.UseFake(t, s)
	unsetKeyCredentials(t)
	t.Setenv("AXM_ACCESS_TOKEN", "expired-token-the-fake-never-issued")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config:      accessTokenTestConfig,
			ExpectError: regexp.MustCompile(`was\s+rejected\s+by\s+Apple`),
		}},
	})

	if n := s.TokenRequests(); n != 0 {
		t.Errorf("token requests = %d, want 0 without key credentials", n)
	}
}

func TestConfigureRequiresTokenOrKey(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)
	unsetKeyCredentials(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config:      accessTokenTestConfig,
			ExpectError: regexp.MustCompile(`(?s)access_token.*client_id`),
		}},
	})
}

func TestAccessTokenWhitespaceTrimmed(t *testing.T) {
	cases := map[string]func(t *testing.T, s *fakeapple.Server) string{
		"environment variable": func(t *testing.T, s *fakeapple.Server) string {
			t.Setenv("AXM_ACCESS_TOKEN", s.IssueToken()+"\n")
			return accessTokenTestConfig
		},
		"attribute": func(t *testing.T, s *fakeapple.Server) string {
			t.Setenv("AXM_ACCESS_TOKEN", "")
			return fmt.Sprintf("provider \"axm\" {\n  access_token = %q\n}\n\n%s", " "+s.IssueToken()+"\n", accessTokenTestConfig)
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			s := fakeapple.New(t)
			acctest.UseFake(t, s)
			unsetKeyCredentials(t)
			config := setup(t, s)

			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: acctest.ProviderFactories,
				Steps:                    []resource.TestStep{{Config: config}},
			})

			if n := s.TokenRequests(); n != 0 {
				t.Errorf("token requests = %d, want 0: the supplied token with surrounding whitespace should be used as is once trimmed", n)
			}
		})
	}
}
