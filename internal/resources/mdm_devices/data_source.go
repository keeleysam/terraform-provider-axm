// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package mdm_devices

import (
	"context"
	"maps"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/neilmartin83/terraform-provider-axm/internal/client"
	"github.com/neilmartin83/terraform-provider-axm/internal/common"
)

var _ datasource.DataSource = &MdmDevicesDataSource{}

// NewMdmDevicesDataSource returns a new data source for all
// MDM-enrolled devices.
func NewMdmDevicesDataSource() datasource.DataSource {
	return &MdmDevicesDataSource{}
}

// MdmDevicesDataSource defines the data source implementation.
type MdmDevicesDataSource struct {
	client *client.Client
}

// MdmDevicesDataSourceModel describes the data source data model.
type MdmDevicesDataSourceModel struct {
	ID       types.String     `tfsdk:"id"`
	Timeouts timeouts.Value   `tfsdk:"timeouts"`
	Devices  []MdmDeviceModel `tfsdk:"devices"`
}

// MdmDeviceModel describes an MDM-enrolled device.
type MdmDeviceModel struct {
	ID                types.String `tfsdk:"id"`
	Type              types.String `tfsdk:"type"`
	DeviceName        types.String `tfsdk:"device_name"`
	EnrolledUserID    types.String `tfsdk:"enrolled_user_id"`
	ProductFamily     types.String `tfsdk:"product_family"`
	SerialNumber      types.String `tfsdk:"serial_number"`
	Model             types.String `tfsdk:"model"`
	DeviceCapacity    types.String `tfsdk:"device_capacity"`
	InstalledAppCount types.Int64  `tfsdk:"installed_app_count"`
}

func (d *MdmDevicesDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_mdm_devices"
}

func (d *MdmDevicesDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	attributes := map[string]schema.Attribute{
		"id": schema.StringAttribute{
			Description: "Identifier of the data source: a hash of the filter values, so it is the same for the same filters.",
			Computed:    true,
		},
		"timeouts": timeouts.Attributes(ctx),
		"devices": schema.ListNestedAttribute{
			Description: "List of MDM-enrolled devices.",
			Computed:    true,
			NestedObject: schema.NestedAttributeObject{
				Attributes: map[string]schema.Attribute{
					"id": schema.StringAttribute{
						Required:    true,
						Description: "The opaque resource ID that uniquely identifies the resource.",
					},
					"type": schema.StringAttribute{
						Computed:    true,
						Description: "The type of the resource.",
					},
					"device_name": schema.StringAttribute{
						Computed:    true,
						Description: "The name of the device.",
					},
					"enrolled_user_id": schema.StringAttribute{
						Computed:    true,
						Description: "The unique identifier of the user enrolled with the device.",
					},
					"product_family": schema.StringAttribute{
						Computed:    true,
						Description: "The product family of the device.",
					},
					"serial_number": schema.StringAttribute{
						Computed:    true,
						Description: "The serial number of the device.",
					},
					"model": schema.StringAttribute{
						Computed:    true,
						Description: "The model identifier of the device.",
					},
					"device_capacity": schema.StringAttribute{
						Computed:    true,
						Description: "The storage capacity of the device, as a human-readable string.",
					},
					"installed_app_count": schema.Int64Attribute{
						Computed:    true,
						Description: "The number of apps installed on the device.",
					},
				},
			},
		},
	}
	maps.Copy(attributes, filterAttributes())
	resp.Schema = schema.Schema{
		Description: "Get a list of devices enrolled in Apple Device Management service, optionally narrowed with filters. Filters combine with AND.",
		Attributes:  attributes,
	}
}

func (d *MdmDevicesDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	c, diags := common.ConfigureClient(req.ProviderData, "Data Source")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	d.client = c
}

func (d *MdmDevicesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	// The filter arguments are read one by one from the configuration, and the state starts as a copy of it so they stay as configured.
	var timeoutsValue timeouts.Value
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("timeouts"), &timeoutsValue)...)
	if resp.Diagnostics.HasError() {
		return
	}
	filter, diags := readFilter(ctx, req.Config)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	readCtx, cancel, timeoutDiags := common.ResolveReadTimeout(ctx, timeoutsValue, common.DefaultReadTimeout)
	resp.Diagnostics.Append(timeoutDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	defer cancel()

	params := filter.QueryParams()
	devices, err := d.client.GetMdmDevices(readCtx, params)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to Read MDM Devices",
			err.Error(),
		)
		return
	}

	models := make([]MdmDeviceModel, 0, len(devices))
	for _, device := range devices {
		models = append(models, MdmDeviceModel{
			ID:                types.StringValue(device.ID),
			Type:              types.StringValue(device.Type),
			DeviceName:        types.StringValue(device.Attributes.DeviceName),
			EnrolledUserID:    types.StringValue(device.Attributes.EnrolledUserID),
			ProductFamily:     types.StringValue(device.Attributes.ProductFamily),
			SerialNumber:      types.StringValue(device.Attributes.SerialNumber),
			Model:             types.StringValue(device.Attributes.Model),
			DeviceCapacity:    types.StringValue(device.Attributes.DeviceCapacity),
			InstalledAppCount: types.Int64PointerValue(device.Attributes.InstalledAppCount),
		})
	}

	resp.State.Raw = req.Config.Raw.Copy()
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), types.StringValue(common.FilterID(params)))...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("devices"), models)...)

	tflog.Debug(ctx, "Read MDM devices", map[string]any{
		"device_count": len(models),
	})
}
