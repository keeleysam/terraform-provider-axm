// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package org_devices

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/neilmartin83/terraform-provider-axm/internal/client"
	"github.com/neilmartin83/terraform-provider-axm/internal/common"
)

var _ datasource.DataSource = &OrgDevicesDataSource{}

// NewOrgDevicesDataSource returns a new data source for all org devices.
func NewOrgDevicesDataSource() datasource.DataSource {
	return &OrgDevicesDataSource{}
}

// OrgDevicesDataSource defines the data source implementation.
type OrgDevicesDataSource struct {
	client *client.Client
}

// OrgDevicesDataSourceModel describes the data source data model.
type OrgDevicesDataSourceModel struct {
	ID                 types.String     `tfsdk:"id"`
	Timeouts           timeouts.Value   `tfsdk:"timeouts"`
	SerialNumber       types.Set        `tfsdk:"serial_number"`
	ProductFamily      types.Set        `tfsdk:"product_family"`
	PurchaseSourceType types.Set        `tfsdk:"purchase_source_type"`
	OrderNumber        types.Set        `tfsdk:"order_number"`
	Status             types.Set        `tfsdk:"status"`
	AddedToOrgDateTime types.Object     `tfsdk:"added_to_org_date_time"`
	OrderDateTime      types.Object     `tfsdk:"order_date_time"`
	Devices            []OrgDeviceModel `tfsdk:"devices"`
}

// OrgDeviceModel describes an org device.
type OrgDeviceModel struct {
	ID                           types.String   `tfsdk:"id"`
	Type                         types.String   `tfsdk:"type"`
	SerialNumber                 types.String   `tfsdk:"serial_number"`
	AddedDateTime                types.String   `tfsdk:"added_to_org_date_time"`
	ReleasedDateTime             types.String   `tfsdk:"released_from_org_date_time"`
	UpdatedDateTime              types.String   `tfsdk:"updated_date_time"`
	DeviceModel                  types.String   `tfsdk:"device_model"`
	ProductFamily                types.String   `tfsdk:"product_family"`
	ProductType                  types.String   `tfsdk:"product_type"`
	DeviceCapacity               types.String   `tfsdk:"device_capacity"`
	PartNumber                   types.String   `tfsdk:"part_number"`
	OrderNumber                  types.String   `tfsdk:"order_number"`
	Color                        types.String   `tfsdk:"color"`
	Status                       types.String   `tfsdk:"status"`
	OrderDateTime                types.String   `tfsdk:"order_date_time"`
	IMEI                         []types.String `tfsdk:"imei"`
	MEID                         []types.String `tfsdk:"meid"`
	EID                          types.String   `tfsdk:"eid"`
	PurchaseSourceID             types.String   `tfsdk:"purchase_source_id"`
	PurchaseSourceType           types.String   `tfsdk:"purchase_source_type"`
	WifiMacAddress               types.String   `tfsdk:"wifi_mac_address"`
	BluetoothMacAddress          types.String   `tfsdk:"bluetooth_mac_address"`
	EthernetMacAddress           []types.String `tfsdk:"ethernet_mac_address"`
	IsMdmMigrationCapable        types.Bool     `tfsdk:"is_mdm_migration_capable"`
	MdmMigrationStatus           types.String   `tfsdk:"mdm_migration_status"`
	MdmMigrationDeadlineDateTime types.String   `tfsdk:"mdm_migration_deadline_date_time"`
}

func (d *OrgDevicesDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_org_devices"
}

func (d *OrgDevicesDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Lists the devices in the organization, whichever MDM server they are assigned to, optionally narrowed with filters. Each filter takes a set of values and a device matching any of them matches the filter; filters combine with AND. Filter values must match exactly; Apple supports no wildcards. Works with either provider scope, `business.api` or `school.api`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "Identifier of the data source: a hash of the filter values, so it is the same for the same filters.",
				Computed:    true,
			},
			"timeouts":               common.DataSourceTimeouts(ctx),
			"serial_number":          common.ValueFilterAttribute("Only return devices with these serial numbers. Matching is exact.", nil),
			"product_family":         common.ValueFilterAttribute("Only return devices of these product families: Mac, iPhone, iPad, iPod, AppleTV, Watch or Vision.", productFamilies),
			"purchase_source_type":   common.ValueFilterAttribute("Only return devices bought from these kinds of purchase source: APPLE, RESELLER or MANUALLY_ADDED.", purchaseSourceTypes),
			"order_number":           common.ValueFilterAttribute("Only return devices from these order numbers. Matching is exact.", nil),
			"status":                 common.ValueFilterAttribute("Only return devices with these assignment statuses: ASSIGNED or UNASSIGNED.", deviceStatuses),
			"added_to_org_date_time": common.DateRangeAttribute("Only return devices added to the organization within this range."),
			"order_date_time":        common.DateRangeAttribute("Only return devices ordered within this range."),
			"devices": schema.ListNestedAttribute{
				Description: "The devices that match every filter, in the order Apple returns them.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							Computed:    true,
							Description: "The device's serial number, which is Apple's ID for an organization device.",
						},
						"type": schema.StringAttribute{
							Computed:    true,
							Description: "The resource type. Always `orgDevices`. The kind of device is in `product_family` and `device_model`.",
						},
						"serial_number": schema.StringAttribute{
							Computed:    true,
							Description: "The device's serial number.",
						},
						"added_to_org_date_time": schema.StringAttribute{
							Computed:    true,
							Description: "The date and time of adding the device to an organization.",
						},
						"released_from_org_date_time": schema.StringAttribute{
							Computed:    true,
							Description: "When the device was released from the organization. Apple fills this in only when one device is read, so expect null here and read `axm_org_device` for a device's release date.",
						},
						"updated_date_time": schema.StringAttribute{
							Computed:    true,
							Description: "The date and time of the most-recent update for the device.",
						},
						"device_model": schema.StringAttribute{
							Computed:    true,
							Description: "The model name, such as iPhone 8.",
						},
						"product_family": schema.StringAttribute{
							Computed:    true,
							Description: "The device's product family: `Mac`, `iPhone`, `iPad`, `iPod`, `AppleTV`, `Watch` or `Vision`. `axm_mdm_devices` and `axm_mdm_server` spell product families differently (`PRODUCT_FAMILY_IPHONE`, `IPHONE`).",
						},
						"product_type": schema.StringAttribute{
							Computed:    true,
							Description: "The device's product type, such as iPhone14,3, iPad13,4 or MacBookPro14,2.",
						},
						"device_capacity": schema.StringAttribute{
							Computed:    true,
							Description: "The storage capacity of the device, such as 64GB.",
						},
						"part_number": schema.StringAttribute{
							Computed:    true,
							Description: "The part number of the device.",
						},
						"order_number": schema.StringAttribute{
							Computed:    true,
							Description: "The order number of the device.",
						},
						"color": schema.StringAttribute{
							Computed:    true,
							Description: "The color of the device.",
						},
						"status": schema.StringAttribute{
							Computed:    true,
							Description: "The device's assignment status: `ASSIGNED` or `UNASSIGNED`. `axm_org_device_assigned_server` reads the server an assigned device belongs to.",
						},
						"order_date_time": schema.StringAttribute{
							Computed:    true,
							Description: "The date and time of placing the device's order.",
						},
						"imei": schema.ListAttribute{
							ElementType: types.StringType,
							Computed:    true,
							Description: "The device's IMEI (if available).",
						},
						"meid": schema.ListAttribute{
							ElementType: types.StringType,
							Computed:    true,
							Description: "The device's MEID (if available).",
						},
						"eid": schema.StringAttribute{
							Computed:    true,
							Description: "The device's EID. An empty string, not null, when the device has none.",
						},
						"purchase_source_id": schema.StringAttribute{
							Computed:    true,
							Description: "The ID of the purchase source: the Apple Customer Number or the Reseller Number. An empty string, not null, when there is none, as for manually added devices.",
						},
						"purchase_source_type": schema.StringAttribute{
							Computed:    true,
							Description: "The type of purchase source: `APPLE`, `RESELLER` or `MANUALLY_ADDED`.",
						},
						"wifi_mac_address": schema.StringAttribute{
							Description: "The device's Wi-Fi MAC address.",
							Computed:    true,
						},
						"bluetooth_mac_address": schema.StringAttribute{
							Description: "The device's Bluetooth MAC address.",
							Computed:    true,
						},
						"ethernet_mac_address": schema.ListAttribute{
							ElementType: types.StringType,
							Computed:    true,
							Description: "The device's built-in Ethernet MAC addresses.",
						},
						"is_mdm_migration_capable": schema.BoolAttribute{
							Computed:    true,
							Description: "Whether the device is eligible for device management service migration.",
						},
						"mdm_migration_status": schema.StringAttribute{
							Computed:    true,
							Description: "The device's device management service migration state: `REQUESTED`, `STARTED`, `SUCCESS` or `FAILED`. Null if no migration has been requested.",
						},
						"mdm_migration_deadline_date_time": schema.StringAttribute{
							Computed:    true,
							Description: "The deadline, an ISO 8601 timestamp, by which the device has to complete its device management service migration. Null if no migration has been requested.",
						},
					},
				},
			},
		},
	}
}

func (d *OrgDevicesDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	c, diags := common.ConfigureClient(req.ProviderData, "Data Source")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	d.client = c
}

func (d *OrgDevicesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data OrgDevicesDataSourceModel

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

	var filter client.OrgDeviceFilter
	var diags diag.Diagnostics
	filter.SerialNumber, diags = common.ToStrings(ctx, data.SerialNumber)
	resp.Diagnostics.Append(diags...)
	filter.ProductFamily, diags = common.ToStrings(ctx, data.ProductFamily)
	resp.Diagnostics.Append(diags...)
	filter.PurchaseSourceType, diags = common.ToStrings(ctx, data.PurchaseSourceType)
	resp.Diagnostics.Append(diags...)
	filter.OrderNumber, diags = common.ToStrings(ctx, data.OrderNumber)
	resp.Diagnostics.Append(diags...)
	filter.Status, diags = common.ToStrings(ctx, data.Status)
	resp.Diagnostics.Append(diags...)
	filter.AddedToOrgDateTime, diags = common.ToRange(ctx, data.AddedToOrgDateTime)
	resp.Diagnostics.Append(diags...)
	filter.OrderDateTime, diags = common.ToRange(ctx, data.OrderDateTime)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}

	devices, err := d.client.GetOrgDevices(readCtx, filter.QueryParams())
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to Read Org Devices",
			err.Error(),
		)
		return
	}

	data.Devices = make([]OrgDeviceModel, 0, len(devices))
	for _, device := range devices {
		deviceModel := OrgDeviceModel{
			ID:                           types.StringValue(device.ID),
			Type:                         types.StringValue(device.Type),
			SerialNumber:                 types.StringValue(device.Attributes.SerialNumber),
			AddedDateTime:                types.StringValue(device.Attributes.AddedToOrgDateTime),
			ReleasedDateTime:             types.StringValue(device.Attributes.ReleasedFromOrgDateTime),
			UpdatedDateTime:              types.StringValue(device.Attributes.UpdatedDateTime),
			DeviceModel:                  types.StringValue(device.Attributes.DeviceModel),
			ProductFamily:                types.StringValue(device.Attributes.ProductFamily),
			ProductType:                  types.StringValue(device.Attributes.ProductType),
			DeviceCapacity:               types.StringValue(device.Attributes.DeviceCapacity),
			PartNumber:                   types.StringValue(device.Attributes.PartNumber),
			OrderNumber:                  types.StringValue(device.Attributes.OrderNumber),
			Color:                        types.StringValue(device.Attributes.Color),
			Status:                       types.StringValue(device.Attributes.Status),
			OrderDateTime:                types.StringValue(device.Attributes.OrderDateTime),
			EID:                          types.StringValue(device.Attributes.EID),
			PurchaseSourceID:             types.StringValue(device.Attributes.PurchaseSourceID),
			PurchaseSourceType:           types.StringValue(device.Attributes.PurchaseSourceType),
			WifiMacAddress:               types.StringValue(device.Attributes.WifiMacAddress),
			BluetoothMacAddress:          types.StringValue(device.Attributes.BluetoothMacAddress),
			EthernetMacAddress:           common.StringsToTypesStrings(device.Attributes.EthernetMacAddress),
			IMEI:                         common.StringsToTypesStrings(device.Attributes.IMEI),
			MEID:                         common.StringsToTypesStrings(device.Attributes.MEID),
			IsMdmMigrationCapable:        types.BoolValue(device.Attributes.IsMdmMigrationCapable),
			MdmMigrationStatus:           types.StringPointerValue(common.StringPointerOrNil(device.Attributes.MdmMigrationStatus)),
			MdmMigrationDeadlineDateTime: types.StringPointerValue(common.StringPointerOrNil(device.Attributes.MdmMigrationDeadlineDateTime)),
		}

		data.Devices = append(data.Devices, deviceModel)
	}

	data.ID = types.StringValue(filterID(filter))

	tflog.Debug(ctx, "Read org devices", map[string]any{
		"device_count": len(data.Devices),
	})

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
