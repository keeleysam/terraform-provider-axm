// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package mdm_server

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/neilmartin83/terraform-provider-axm/internal/client"
	"github.com/neilmartin83/terraform-provider-axm/internal/common"
)

var _ datasource.DataSource = &MdmServerDataSource{}

// NewMdmServerDataSource returns a new data source for a single MDM server.
func NewMdmServerDataSource() datasource.DataSource {
	return &MdmServerDataSource{}
}

// MdmServerDataSource defines the data source implementation.
type MdmServerDataSource struct {
	client *client.Client
}

// MdmServerDataSourceModel describes the data source data model.
type MdmServerDataSourceModel struct {
	ID                     types.String   `tfsdk:"id"`
	Timeouts               timeouts.Value `tfsdk:"timeouts"`
	Type                   types.String   `tfsdk:"type"`
	ServerName             types.String   `tfsdk:"server_name"`
	ServerType             types.String   `tfsdk:"server_type"`
	Status                 types.String   `tfsdk:"status"`
	DefaultProductFamilies types.Set      `tfsdk:"default_product_families"`
	LastConnectedDateTime  types.String   `tfsdk:"last_connected_date_time"`
	LastConnectedIp        types.String   `tfsdk:"last_connected_ip"`
	EnableMdmDisownFlag    types.Bool     `tfsdk:"enable_mdm_disown_flag"`
	CreatedDateTime        types.String   `tfsdk:"created_date_time"`
	UpdatedDateTime        types.String   `tfsdk:"updated_date_time"`
}

func (d *MdmServerDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_mdm_server"
}

func (d *MdmServerDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Fetches one MDM server (device management service) by ID, with the same attributes as the `axm_mdm_server` resource. Use `axm_mdm_servers` to find a server's ID by name, and `axm_mdm_server_devices` for the devices assigned to it.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Required:    true,
				Description: "The MDM server's ID, assigned by Apple: 32 upper-case hexadecimal characters.",
			},
			"timeouts": common.DataSourceTimeouts(ctx),
			"type": schema.StringAttribute{
				Computed:    true,
				Description: "The resource type. Always `mdmServers`.",
			},
			"server_name": schema.StringAttribute{
				Computed:    true,
				Description: "The MDM server's name.",
			},
			"server_type": schema.StringAttribute{
				Computed:    true,
				Description: "The server type: `MDM` for a server you add (every server `axm_mdm_server` creates), `APPLE_MDM` for Apple Business's built-in device management, or `APPLE_CONFIGURATOR` for the Apple Configurator service.",
			},
			"status": schema.StringAttribute{
				Computed:    true,
				Description: "The server's status: `ACTIVE`, `INACTIVE` or `DELETED`.",
			},
			"default_product_families": schema.SetAttribute{
				ElementType: types.StringType,
				Computed:    true,
				Description: "Device types for which this is the default MDM server, so that new devices of those types are assigned to it: any of `APPLE_TV`, `IPAD`, `IPHONE`, `IPOD`, `MAC`, `VISION`, `WATCH`. Apple spells these differently from `product_family` on `axm_org_devices` and `axm_mdm_devices`. Empty when it is the default for none.",
			},
			"last_connected_date_time": schema.StringAttribute{
				Computed:    true,
				Description: "When the MDM server last connected to Apple. Null if it never has; in testing it was null for the `APPLE_MDM` and `APPLE_CONFIGURATOR` servers. Whether this has the same 8-hour offset as `created_date_time` has not been checked.",
			},
			"last_connected_ip": schema.StringAttribute{
				Computed:    true,
				Description: "The IP address the MDM server last connected to Apple from. Null if it never has.",
			},
			"enable_mdm_disown_flag": schema.BoolAttribute{
				Computed:    true,
				Description: "Whether the MDM server may disown its devices, which most likely removes them from the organization permanently (the same outcome as the `axm_org_device_release` action). Apple's default is `true`.",
			},
			"created_date_time": schema.StringAttribute{
				Computed:    true,
				Description: "When the server was created. Apple returns MDM server timestamps about 8 hours off: Pacific time labeled `Z` (UTC).",
			},
			"updated_date_time": schema.StringAttribute{
				Computed:    true,
				Description: "When the server was last updated. Apple returns MDM server timestamps about 8 hours off: Pacific time labeled `Z` (UTC).",
			},
		},
	}
}

func (d *MdmServerDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	c, diags := common.ConfigureClient(req.ProviderData, "Data Source")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	d.client = c
}

func (d *MdmServerDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data MdmServerDataSourceModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	readCtx, cancel, timeoutDiags := common.ResolveReadTimeout(ctx, data.Timeouts, common.DefaultReadTimeout)
	resp.Diagnostics.Append(timeoutDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	defer cancel()

	srv, err := d.client.GetMdmServer(readCtx, data.ID.ValueString(), nil)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read MDM server", err.Error())
		return
	}

	data.Type = types.StringValue(srv.Type)
	data.ServerName = types.StringValue(srv.Attributes.ServerName)
	data.ServerType = types.StringValue(srv.Attributes.ServerType)
	data.Status = common.StringPointerToTypesString(srv.Attributes.Status)
	families := srv.Attributes.DefaultProductFamilies
	if families == nil {
		families = []client.MdmServerProductFamily{}
	}
	familySet, diags := common.StringsToSet(families)
	resp.Diagnostics.Append(diags...)
	data.DefaultProductFamilies = familySet
	data.LastConnectedDateTime = types.StringPointerValue(srv.Attributes.LastConnectedDateTime)
	data.LastConnectedIp = types.StringPointerValue(srv.Attributes.LastConnectedIp)
	data.EnableMdmDisownFlag = types.BoolPointerValue(srv.Attributes.EnableMdmDisownFlag)
	data.CreatedDateTime = types.StringValue(srv.Attributes.CreatedDateTime)
	data.UpdatedDateTime = types.StringValue(srv.Attributes.UpdatedDateTime)

	tflog.Debug(ctx, "Read MDM server", map[string]any{
		"mdm_server_id": data.ID.ValueString(),
	})

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
