// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package org_device_assigned_server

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

var _ datasource.DataSource = &OrgDeviceAssignedServerDataSource{}

// NewOrgDeviceAssignedServerDataSource returns a new data source for a device's assigned MDM server.
func NewOrgDeviceAssignedServerDataSource() datasource.DataSource {
	return &OrgDeviceAssignedServerDataSource{}
}

// OrgDeviceAssignedServerDataSource defines the data source implementation.
type OrgDeviceAssignedServerDataSource struct {
	client *client.Client
}

// OrgDeviceAssignedServerDataSourceModel describes the data source data model.
type OrgDeviceAssignedServerDataSourceModel struct {
	ID              types.String   `tfsdk:"id"`
	Timeouts        timeouts.Value `tfsdk:"timeouts"`
	DeviceID        types.String   `tfsdk:"device_id"`
	MdmServerID     types.String   `tfsdk:"mdm_server_id"`
	ServerName      types.String   `tfsdk:"server_name"`
	ServerType      types.String   `tfsdk:"server_type"`
	CreatedDateTime types.String   `tfsdk:"created_date_time"`
	UpdatedDateTime types.String   `tfsdk:"updated_date_time"`
}

func (d *OrgDeviceAssignedServerDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_org_device_assigned_server"
}

func (d *OrgDeviceAssignedServerDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Retrieves the MDM server assigned to a specific device. When the device is not assigned to a server (Apple answers 404), the server attributes are null instead of the read failing. A serial number Apple does not know is expected to return 404 as well (Apple documents 404 Not Found for this request; not verified), so null server attributes do not prove that the device exists; use the `axm_org_device` data source to check that. Works with either provider scope, `business.api` or `school.api`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "Same as `device_id`.",
				Computed:    true,
			},
			"timeouts": common.DataSourceTimeouts(ctx),
			"device_id": schema.StringAttribute{
				Description: "The device's serial number, which is Apple's ID for an organization device.",
				Required:    true,
			},
			"mdm_server_id": schema.StringAttribute{
				Description: "The ID of the assigned MDM server. Null when the device is not assigned to one.",
				Computed:    true,
			},
			"server_name": schema.StringAttribute{
				Description: "The assigned MDM server's name. Null when the device is not assigned to one.",
				Computed:    true,
			},
			"server_type": schema.StringAttribute{
				Description: "The type of the assigned MDM server: `MDM` for a server you add, `APPLE_MDM` for Apple Business's built-in device management, or `APPLE_CONFIGURATOR` for the Apple Configurator service. Null when the device is not assigned to one.",
				Computed:    true,
			},
			"created_date_time": schema.StringAttribute{
				Description: "When the assigned MDM server was created (a property of the server, not of the assignment). Null when the device is not assigned to one. Apple returns MDM server timestamps about 8 hours off: Pacific time labeled `Z` (UTC).",
				Computed:    true,
			},
			"updated_date_time": schema.StringAttribute{
				Description: "When the assigned MDM server was last updated (a property of the server, not of the assignment). Null when the device is not assigned to one. Apple returns MDM server timestamps about 8 hours off: Pacific time labeled `Z` (UTC).",
				Computed:    true,
			},
		},
	}
}

func (d *OrgDeviceAssignedServerDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	c, diags := common.ConfigureClient(req.ProviderData, "Data Source")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	d.client = c
}

func (d *OrgDeviceAssignedServerDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data OrgDeviceAssignedServerDataSourceModel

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

	data.ID = data.DeviceID
	data.MdmServerID = types.StringNull()
	data.ServerName = types.StringNull()
	data.ServerType = types.StringNull()
	data.CreatedDateTime = types.StringNull()
	data.UpdatedDateTime = types.StringNull()

	server, err := d.client.GetOrgDeviceAssignedServer(readCtx, data.DeviceID.ValueString(), nil)
	switch {
	case client.IsNotFound(err):
		// Apple answers 404 for a device that has no assigned server, which is a normal state, not an error.
	case err != nil:
		resp.Diagnostics.AddError(
			"Unable to Read Device Assigned Server",
			err.Error(),
		)
		return
	default:
		data.MdmServerID = types.StringValue(server.ID)
		data.ServerName = types.StringValue(server.Attributes.ServerName)
		data.ServerType = types.StringValue(server.Attributes.ServerType)
		data.CreatedDateTime = types.StringValue(server.Attributes.CreatedDateTime)
		data.UpdatedDateTime = types.StringValue(server.Attributes.UpdatedDateTime)
	}

	tflog.Debug(ctx, "Read org device assigned server", map[string]any{
		"device_id": data.DeviceID.ValueString(),
		"assigned":  !data.MdmServerID.IsNull(),
	})

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
