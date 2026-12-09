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

// NewMdmDevicesDataSource returns a new data source for all MDM-enrolled devices.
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
		"timeouts": common.DataSourceTimeouts(ctx),
		"devices": schema.ListNestedAttribute{
			Description: "The devices that match every filter, in the order Apple returns them.",
			Computed:    true,
			NestedObject: schema.NestedAttributeObject{
				Attributes: map[string]schema.Attribute{
					"id": schema.StringAttribute{
						Computed:    true,
						Description: "The device's ID in Apple's built-in device management. Apple's examples show it equal to the serial number, which has not been checked against a live device; pass this value, not the serial number, to `axm_mdm_device`.",
					},
					"type": schema.StringAttribute{
						Computed:    true,
						Description: "The resource type. Always `mdmDevices`.",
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
						Description: "The product family of the device: `PRODUCT_FAMILY_UNKNOWN`, `PRODUCT_FAMILY_IPAD`, `PRODUCT_FAMILY_IPOD`, `PRODUCT_FAMILY_IPHONE`, `PRODUCT_FAMILY_APPLE_TV`, `PRODUCT_FAMILY_MAC`, `PRODUCT_FAMILY_WATCH` or `PRODUCT_FAMILY_VISION`. `axm_org_devices` spells product families differently (`iPhone`, `Mac`).",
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
						Description: "The storage capacity of the device, as a human-readable string such as 512GB.",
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
		Description: "Lists devices enrolled in Apple Business's built-in device management (the `APPLE_MDM` server), optionally narrowed with filters. Devices managed by a third-party MDM server are not returned; `axm_org_devices` lists every device in the organization. Every filter takes a single value, and filters combine with AND. Apple's built-in device management was not available for live testing, so the filters have been checked only against Apple's documentation and a fake of the API; where Apple does not say how a filter matches, the description says so.",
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
