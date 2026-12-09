// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package mdm_server

import (
	"context"
	"slices"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/list"
	listschema "github.com/hashicorp/terraform-plugin-framework/list/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/neilmartin83/terraform-provider-axm/internal/client"
	"github.com/neilmartin83/terraform-provider-axm/internal/common"
)

var (
	_ list.ListResource              = &MdmServerListResource{}
	_ list.ListResourceWithConfigure = &MdmServerListResource{}
)

// NewMdmServerListResource returns the list resource for axm_mdm_server, for terraform query.
func NewMdmServerListResource() list.ListResource {
	return &MdmServerListResource{}
}

// MdmServerListResource lists MDM servers for terraform query.
type MdmServerListResource struct {
	client *client.Client
}

func (r *MdmServerListResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_mdm_server"
}

func (r *MdmServerListResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	c, diags := common.ConfigureClient(req.ProviderData, "List")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.client = c
}

func (r *MdmServerListResource) ListResourceConfigSchema(ctx context.Context, req list.ListResourceSchemaRequest, resp *list.ListResourceSchemaResponse) {
	resp.Schema = listschema.Schema{
		Description: "Finds MDM servers in Apple Business, to import them as `axm_mdm_server` resources with `terraform query` (Terraform 1.14 or later). Each result is shown under the server's name and identified by its ID. The filters are applied by the provider after Apple returns every server.",
		Attributes: map[string]listschema.Attribute{
			"server_name": listschema.StringAttribute{
				Optional:    true,
				Description: "Only servers with this name (case-insensitive).",
			},
			"server_name_contains": listschema.StringAttribute{
				Optional:    true,
				Description: "Only servers whose name contains this text (case-insensitive).",
			},
			"server_type": listschema.StringAttribute{
				Optional:    true,
				Description: "Only servers of this type: `MDM` for servers you add, `APPLE_MDM` for Apple Business's built-in device management, or `APPLE_CONFIGURATOR`.",
				Validators: []validator.String{
					stringvalidator.OneOf("MDM", "APPLE_CONFIGURATOR", "APPLE_MDM"),
				},
			},
		},
	}
}

func (r *MdmServerListResource) List(ctx context.Context, req list.ListRequest, stream *list.ListResultsStream) {
	if r.client == nil {
		stream.Results = list.ListResultsStreamDiagnostics(diag.Diagnostics{
			diag.NewErrorDiagnostic("Unconfigured Provider", "The provider has not been configured yet. Re-run the command after `terraform init` has completed successfully."),
		})
		return
	}

	var config mdmServerListModel
	if diags := req.Config.Get(ctx, &config); diags.HasError() {
		stream.Results = list.ListResultsStreamDiagnostics(diags)
		return
	}

	servers, err := r.client.GetMdmServers(ctx, nil)
	if err != nil {
		stream.Results = list.ListResultsStreamDiagnostics(diag.Diagnostics{
			diag.NewErrorDiagnostic("Unable to list MDM servers", err.Error()),
		})
		return
	}

	filtered := filterServers(servers, config)
	if req.Limit > 0 && int64(len(filtered)) > req.Limit {
		filtered = filtered[:req.Limit]
	}
	if len(filtered) == 0 {
		stream.Results = list.NoListResults
		return
	}

	results := make([]list.ListResult, 0, len(filtered))
	for i := range filtered {
		srv := &filtered[i]
		result := req.NewListResult(ctx)
		result.DisplayName = srv.Attributes.ServerName
		result.Diagnostics.Append(result.Identity.Set(ctx, mdmServerIdentityModel{ID: types.StringValue(srv.ID)})...)
		if req.IncludeResource {
			m, diags := newListedModel(srv)
			result.Diagnostics.Append(diags...)
			result.Diagnostics.Append(result.Resource.Set(ctx, m)...)
		}
		results = append(results, result)
	}
	stream.Results = slices.Values(results)
}

// filterServers applies the list resource's filters. Name filters ignore case and surrounding spaces; empty filters match everything.
func filterServers(servers []client.MdmServer, cfg mdmServerListModel) []client.MdmServer {
	name := normalizedFilter(cfg.ServerName)
	contains := normalizedFilter(cfg.ServerNameContains)
	serverType := normalizedFilter(cfg.ServerType)
	var out []client.MdmServer
	for _, srv := range servers {
		current := strings.ToLower(strings.TrimSpace(srv.Attributes.ServerName))
		switch {
		case serverType != "" && strings.ToLower(srv.Attributes.ServerType) != serverType:
		case name != "" && current != name:
		case contains != "" && !strings.Contains(current, contains):
		default:
			out = append(out, srv)
		}
	}
	return out
}

func normalizedFilter(v types.String) string {
	if v.IsNull() || v.IsUnknown() {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(v.ValueString()))
}
