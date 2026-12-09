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
	ServerID      types.String   `tfsdk:"server_id"`
	SerialNumbers []types.String `tfsdk:"serial_numbers"`
}

func (d *MdmServerDevicesDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_mdm_server_devices"
}

func (d *MdmServerDevicesDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Retrieves the list of device serial numbers assigned to a specific MDM server.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The opaque resource ID that uniquely identifies the resource.",
				Computed:    true,
			},
			"timeouts": timeouts.Attributes(ctx),
			"server_id": schema.StringAttribute{
				Description: "The opaque resource ID that uniquely identifies the MDM server to get serial numbers for.",
				Required:    true,
			},
			"serial_numbers": schema.ListAttribute{
				Description: "List of device serial numbers assigned to this MDM server.",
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

	serialNumbers, err := d.client.GetMdmServerDeviceIDs(readCtx, data.ServerID.ValueString())

	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to Read MDM Server Devices",
			err.Error(),
		)
		return
	}

	data.SerialNumbers = common.StringsToTypesStrings(serialNumbers)
	data.ID = data.ServerID

	tflog.Debug(ctx, "Read MDM server devices", map[string]any{
		"server_id":      data.ServerID.ValueString(),
		"serial_numbers": serialNumbers,
	})

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
