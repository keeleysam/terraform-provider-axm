// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/resource"

	"github.com/neilmartin83/terraform-provider-axm/internal/client"
)

// scopeSentence is how a description says that a construct needs the business scope.
const scopeSentence = "Requires `scope = \"business.api\"` (Apple Business only)."

func schoolClient(t *testing.T) *client.Client {
	t.Helper()
	c, err := client.New(client.ClientOptions{
		BaseURL:    "https://example.com",
		TeamID:     "team",
		ClientID:   "client",
		KeyID:      "key",
		Scope:      "school.api",
		PrivateKey: "key",
	})
	if err != nil {
		t.Fatalf("creating a school.api client: %v", err)
	}
	return c
}

// checkScopeSentence fails when the description and the Configure result disagree: a construct that refuses school.api must say it needs business.api, and one that accepts it must not.
func checkScopeSentence(t *testing.T, name, description string, refused bool) {
	t.Helper()
	says := strings.Contains(description, scopeSentence)
	switch {
	case refused && !says:
		t.Errorf("%s refuses scope = \"school.api\" but its description does not say %q", name, scopeSentence)
	case !refused && says:
		t.Errorf("%s works with scope = \"school.api\" but its description says %q", name, scopeSentence)
	}
}

// TestDataSourceScopeDocumented checks that every data source that refuses the school.api scope says so in its description, in the same words, and that none of the others claims to.
func TestDataSourceScopeDocumented(t *testing.T) {
	ctx := context.Background()
	c := schoolClient(t)
	p := &AxmProvider{}
	for _, newDataSource := range p.DataSources(ctx) {
		ds := newDataSource()
		var meta datasource.MetadataResponse
		ds.Metadata(ctx, datasource.MetadataRequest{ProviderTypeName: "axm"}, &meta)
		var schema datasource.SchemaResponse
		ds.Schema(ctx, datasource.SchemaRequest{}, &schema)
		configurable, ok := ds.(datasource.DataSourceWithConfigure)
		if !ok {
			t.Fatalf("%s has no Configure method", meta.TypeName)
		}
		var resp datasource.ConfigureResponse
		configurable.Configure(ctx, datasource.ConfigureRequest{ProviderData: c}, &resp)
		checkScopeSentence(t, meta.TypeName+" data source", schema.Schema.Description, resp.Diagnostics.HasError())
	}
}

// TestListResourceScopeDocumented does the same for list resources.
func TestListResourceScopeDocumented(t *testing.T) {
	ctx := context.Background()
	c := schoolClient(t)
	p := &AxmProvider{}
	for _, newListResource := range p.ListResources(ctx) {
		lr := newListResource()
		var meta resource.MetadataResponse
		lr.Metadata(ctx, resource.MetadataRequest{ProviderTypeName: "axm"}, &meta)
		var schema list.ListResourceSchemaResponse
		lr.ListResourceConfigSchema(ctx, list.ListResourceSchemaRequest{}, &schema)
		configurable, ok := lr.(list.ListResourceWithConfigure)
		if !ok {
			t.Fatalf("%s list resource has no Configure method", meta.TypeName)
		}
		var resp resource.ConfigureResponse
		configurable.Configure(ctx, resource.ConfigureRequest{ProviderData: c}, &resp)
		checkScopeSentence(t, meta.TypeName+" list resource", schema.Schema.Description, resp.Diagnostics.HasError())
	}
}
