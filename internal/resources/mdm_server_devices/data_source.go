// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package mdm_server_devices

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

var _ datasource.DataSource = &MdmServerDevicesDataSource{}

// NewMdmServerDevicesDataSource returns a new data source for MDM server serial numbers.
func NewMdmServerDevicesDataSource() datasource.DataSource {
	return &MdmServerDevicesDataSource{}
}

// MdmServerDevicesDataSource defines the data source implementation.
type MdmServerDevicesDataSource struct {
	client *client.Client
}

// MdmServerDevicesDataSourceModel describes the data source data model.
type MdmServerDevicesDataSourceModel struct {
	ID            types.String   `tfsdk:"id"`
	Timeouts      timeouts.Value `tfsdk:"timeouts"`
	MdmServerID   types.String   `tfsdk:"mdm_server_id"`
	SerialNumbers []types.String `tfsdk:"serial_numbers"`
}

func (d *MdmServerDevicesDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_mdm_server_devices"
}

func (d *MdmServerDevicesDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Retrieves the serial numbers of the devices assigned to one MDM server, however they were assigned (by Terraform, in Apple Business, by a default device type or by a blueprint).",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "Same as `mdm_server_id`.",
				Computed:    true,
			},
			"timeouts": common.DataSourceTimeouts(ctx),
			"mdm_server_id": schema.StringAttribute{
				Description: "The ID of the MDM server whose devices to list, for example `axm_mdm_server.example.id` or an ID from `axm_mdm_servers`.",
				Required:    true,
			},
			"serial_numbers": schema.ListAttribute{
				Description: "The serial numbers of the devices assigned to the server. A serial number is also the device's ID in `axm_org_device` and `axm_org_device_assigned_server`.",
				Computed:    true,
				ElementType: types.StringType,
			},
		},
	}
}

func (d *MdmServerDevicesDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	c, diags := common.ConfigureClient(req.ProviderData, "Data Source")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	d.client = c
}

func (d *MdmServerDevicesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data MdmServerDevicesDataSourceModel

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

	serialNumbers, err := d.client.GetMdmServerDeviceIDs(readCtx, data.MdmServerID.ValueString())

	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to Read MDM Server Devices",
			err.Error(),
		)
		return
	}

	data.SerialNumbers = common.StringsToTypesStrings(serialNumbers)
	data.ID = data.MdmServerID

	tflog.Debug(ctx, "Read MDM server devices", map[string]any{
		"mdm_server_id":  data.MdmServerID.ValueString(),
		"serial_numbers": serialNumbers,
	})

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
