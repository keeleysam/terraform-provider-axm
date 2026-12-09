// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package mdm_server

import (
	"context"
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/list"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/neilmartin83/terraform-provider-axm/internal/client"
)

func TestMdmServerListResource_metadataAndSchema(t *testing.T) {
	r := NewMdmServerListResource()
	var meta resource.MetadataResponse
	r.Metadata(context.Background(), resource.MetadataRequest{ProviderTypeName: "axm"}, &meta)
	if meta.TypeName != "axm_mdm_server" {
		t.Fatalf("type name = %q", meta.TypeName)
	}
	var sch list.ListResourceSchemaResponse
	r.ListResourceConfigSchema(context.Background(), list.ListResourceSchemaRequest{}, &sch)
	for _, a := range []string{"server_name", "server_name_contains", "server_type"} {
		if _, ok := sch.Schema.Attributes[a]; !ok {
			t.Errorf("list schema has no %q", a)
		}
	}
}

func TestMdmServerListResource_filters(t *testing.T) {
	servers := []client.MdmServer{
		{ID: "1", Attributes: client.MdmServerAttribute{ServerName: "Fleet Production", ServerType: "MDM"}},
		{ID: "2", Attributes: client.MdmServerAttribute{ServerName: "Fleet Staging", ServerType: "MDM"}},
		{ID: "3", Attributes: client.MdmServerAttribute{ServerName: "Configurator", ServerType: "APPLE_CONFIGURATOR"}},
	}
	cases := map[string]struct {
		cfg  mdmServerListModel
		want []string
	}{
		"no filters":     {mdmServerListModel{}, []string{"1", "2", "3"}},
		"exact name":     {mdmServerListModel{ServerName: types.StringValue(" fleet production ")}, []string{"1"}},
		"name contains":  {mdmServerListModel{ServerNameContains: types.StringValue("FLEET")}, []string{"1", "2"}},
		"server type":    {mdmServerListModel{ServerType: types.StringValue("APPLE_CONFIGURATOR")}, []string{"3"}},
		"combined":       {mdmServerListModel{ServerNameContains: types.StringValue("staging"), ServerType: types.StringValue("MDM")}, []string{"2"}},
		"nothing found":  {mdmServerListModel{ServerName: types.StringValue("missing")}, nil},
		"empty is unset": {mdmServerListModel{ServerName: types.StringValue("  ")}, []string{"1", "2", "3"}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var got []string
			for _, s := range filterServers(servers, tc.cfg) {
				got = append(got, s.ID)
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
