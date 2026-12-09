// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package mdm_servers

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

var _ datasource.DataSource = &MdmServersDataSource{}

// NewMdmServersDataSource returns a new data source for all MDM servers.
func NewMdmServersDataSource() datasource.DataSource {
	return &MdmServersDataSource{}
}

// MdmServersDataSource defines the data source implementation.
type MdmServersDataSource struct {
	client *client.Client
}

// MdmServersDataSourceModel describes the data source data model.
type MdmServersDataSourceModel struct {
	ID       types.String     `tfsdk:"id"`
	Timeouts timeouts.Value   `tfsdk:"timeouts"`
	Servers  []MdmServerModel `tfsdk:"servers"`
}

// MdmServerModel describes a MDM server.
type MdmServerModel struct {
	ID                     types.String `tfsdk:"id"`
	Type                   types.String `tfsdk:"type"`
	ServerName             types.String `tfsdk:"server_name"`
	ServerType             types.String `tfsdk:"server_type"`
	Status                 types.String `tfsdk:"status"`
	DefaultProductFamilies types.Set    `tfsdk:"default_product_families"`
	EnableMdmDisownFlag    types.Bool   `tfsdk:"enable_mdm_disown_flag"`
	LastConnectedDateTime  types.String `tfsdk:"last_connected_date_time"`
	LastConnectedIp        types.String `tfsdk:"last_connected_ip"`
	CreatedDateTime        types.String `tfsdk:"created_date_time"`
	UpdatedDateTime        types.String `tfsdk:"updated_date_time"`
}

func (d *MdmServersDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_mdm_servers"
}

func (d *MdmServersDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Fetches every MDM server (device management service) in the organization, including Apple's own: `APPLE_MDM` (Apple Business's built-in device management) and `APPLE_CONFIGURATOR` (devices added with Apple Configurator). Use `axm_mdm_server` for one server by ID and `axm_mdm_server_devices` for the devices assigned to one.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "Always `mdm_servers`.",
				Computed:    true,
			},
			"timeouts": common.DataSourceTimeouts(ctx),
			"servers": schema.ListNestedAttribute{
				Description: "The MDM servers, in the order Apple returns them.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							Description: "The MDM server's ID, assigned by Apple: 32 upper-case hexadecimal characters.",
							Computed:    true,
						},
						"type": schema.StringAttribute{
							Description: "The resource type. Always `mdmServers`.",
							Computed:    true,
						},
						"server_name": schema.StringAttribute{
							Description: "The MDM server's name.",
							Computed:    true,
						},
						"server_type": schema.StringAttribute{
							Description: "The server type: `MDM` for a server you add (every server `axm_mdm_server` creates), `APPLE_MDM` for Apple Business's built-in device management, or `APPLE_CONFIGURATOR` for the Apple Configurator service.",
							Computed:    true,
						},
						"status": schema.StringAttribute{
							Description: "The server's status: `ACTIVE`, `INACTIVE` or `DELETED`.",
							Computed:    true,
						},
						"default_product_families": schema.SetAttribute{
							ElementType: types.StringType,
							Description: "Device types for which this is the default MDM server, so that new devices of those types are assigned to it: any of `APPLE_TV`, `IPAD`, `IPHONE`, `IPOD`, `MAC`, `VISION`, `WATCH`. Apple spells these differently from `product_family` on `axm_org_devices` and `axm_mdm_devices`. Empty when it is the default for none.",
							Computed:    true,
						},
						"enable_mdm_disown_flag": schema.BoolAttribute{
							Description: "Whether the MDM server may disown its devices, which most likely removes them from the organization permanently (the same outcome as the `axm_org_device_release` action). Apple's default is `true`.",
							Computed:    true,
						},
						"last_connected_date_time": schema.StringAttribute{
							Description: "When the MDM server last connected to Apple. Null if it never has; in testing it was null for the `APPLE_MDM` and `APPLE_CONFIGURATOR` servers, so filter on `server_type = \"MDM\"` when looking for servers that stopped connecting. Whether this has the same 8-hour offset as `created_date_time` has not been checked.",
							Computed:    true,
						},
						"last_connected_ip": schema.StringAttribute{
							Description: "The IP address the MDM server last connected to Apple from. Null if it never has.",
							Computed:    true,
						},
						"created_date_time": schema.StringAttribute{
							Description: "When the server was created. Apple returns MDM server timestamps about 8 hours off: Pacific time labeled `Z` (UTC).",
							Computed:    true,
						},
						"updated_date_time": schema.StringAttribute{
							Description: "When the server was last updated. Apple returns MDM server timestamps about 8 hours off: Pacific time labeled `Z` (UTC).",
							Computed:    true,
						},
					},
				},
			},
		},
	}
}

func (d *MdmServersDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	c, diags := common.ConfigureClient(req.ProviderData, "Data Source")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	d.client = c
}

func (d *MdmServersDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data MdmServersDataSourceModel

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

	servers, err := d.client.GetMdmServers(readCtx, nil)

	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to Read MDM Servers",
			err.Error(),
		)
		return
	}

	data.Servers = make([]MdmServerModel, 0, len(servers))
	for _, server := range servers {
		families, diags := common.StringsToSet(server.Attributes.DefaultProductFamilies)
		resp.Diagnostics.Append(diags...)
		if resp.Diagnostics.HasError() {
			return
		}
		serverModel := MdmServerModel{
			ID:                     types.StringValue(server.ID),
			Type:                   types.StringValue(server.Type),
			ServerName:             types.StringValue(server.Attributes.ServerName),
			ServerType:             types.StringValue(server.Attributes.ServerType),
			Status:                 common.StringPointerToTypesString(server.Attributes.Status),
			DefaultProductFamilies: families,
			EnableMdmDisownFlag:    types.BoolPointerValue(server.Attributes.EnableMdmDisownFlag),
			LastConnectedDateTime:  types.StringPointerValue(server.Attributes.LastConnectedDateTime),
			LastConnectedIp:        types.StringPointerValue(server.Attributes.LastConnectedIp),
			CreatedDateTime:        types.StringValue(server.Attributes.CreatedDateTime),
			UpdatedDateTime:        types.StringValue(server.Attributes.UpdatedDateTime),
		}
		data.Servers = append(data.Servers, serverModel)
	}

	data.ID = types.StringValue("mdm_servers")

	tflog.Debug(ctx, "Read MDM servers", map[string]any{
		"data": data,
	})

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
