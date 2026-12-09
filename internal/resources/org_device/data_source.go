// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package org_device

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

var _ datasource.DataSource = &OrgDeviceDataSource{}

// NewOrgDeviceDataSource returns a new data source for a single org device.
func NewOrgDeviceDataSource() datasource.DataSource {
	return &OrgDeviceDataSource{}
}

// OrgDeviceDataSource defines the data source implementation.
type OrgDeviceDataSource struct {
	client *client.Client
}

// OrgDeviceDataSourceModel describes the data source data model.
type OrgDeviceDataSourceModel struct {
	ID                           types.String   `tfsdk:"id"`
	Timeouts                     timeouts.Value `tfsdk:"timeouts"`
	Type                         types.String   `tfsdk:"type"`
	SerialNumber                 types.String   `tfsdk:"serial_number"`
	AddedToOrgDateTime           types.String   `tfsdk:"added_to_org_date_time"`
	ReleasedFromOrgDateTime      types.String   `tfsdk:"released_from_org_date_time"`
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

func (d *OrgDeviceDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_org_device"
}

func (d *OrgDeviceDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Fetches one device in the organization by serial number, whichever MDM server it is assigned to. Works with either provider scope, `business.api` or `school.api`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Required:    true,
				Description: "The device's serial number, which is Apple's ID for an organization device.",
			},
			"timeouts": common.DataSourceTimeouts(ctx),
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
				Description: "When the device was released from the organization. Null if it has not been released.",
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
	}
}

func (d *OrgDeviceDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	c, diags := common.ConfigureClient(req.ProviderData, "Data Source")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	d.client = c
}

func (d *OrgDeviceDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data OrgDeviceDataSourceModel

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

	device, err := d.client.GetOrgDevice(readCtx, data.ID.ValueString(), nil)

	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to Read Org Device",
			err.Error(),
		)
		return
	}

	data.ID = types.StringValue(device.ID)
	data.Type = types.StringValue(device.Type)
	data.SerialNumber = types.StringValue(device.Attributes.SerialNumber)
	data.AddedToOrgDateTime = types.StringValue(device.Attributes.AddedToOrgDateTime)
	data.ReleasedFromOrgDateTime = types.StringPointerValue(common.StringPointerOrNil(device.Attributes.ReleasedFromOrgDateTime))
	data.UpdatedDateTime = types.StringValue(device.Attributes.UpdatedDateTime)
	data.DeviceModel = types.StringValue(device.Attributes.DeviceModel)
	data.ProductFamily = types.StringValue(device.Attributes.ProductFamily)
	data.ProductType = types.StringValue(device.Attributes.ProductType)
	data.DeviceCapacity = types.StringValue(device.Attributes.DeviceCapacity)
	data.PartNumber = types.StringValue(device.Attributes.PartNumber)
	data.OrderNumber = types.StringValue(device.Attributes.OrderNumber)
	data.Color = types.StringValue(device.Attributes.Color)
	data.Status = types.StringValue(device.Attributes.Status)
	data.OrderDateTime = types.StringValue(device.Attributes.OrderDateTime)
	data.EID = types.StringValue(device.Attributes.EID)
	data.PurchaseSourceID = types.StringValue(device.Attributes.PurchaseSourceID)
	data.PurchaseSourceType = types.StringValue(device.Attributes.PurchaseSourceType)
	data.WifiMacAddress = types.StringValue(device.Attributes.WifiMacAddress)
	data.BluetoothMacAddress = types.StringValue(device.Attributes.BluetoothMacAddress)

	data.EthernetMacAddress = common.StringsToTypesStrings(device.Attributes.EthernetMacAddress)
	data.IMEI = common.StringsToTypesStrings(device.Attributes.IMEI)
	data.MEID = common.StringsToTypesStrings(device.Attributes.MEID)
	data.IsMdmMigrationCapable = types.BoolValue(device.Attributes.IsMdmMigrationCapable)
	data.MdmMigrationStatus = types.StringPointerValue(common.StringPointerOrNil(device.Attributes.MdmMigrationStatus))
	data.MdmMigrationDeadlineDateTime = types.StringPointerValue(common.StringPointerOrNil(device.Attributes.MdmMigrationDeadlineDateTime))

	tflog.Debug(ctx, "Read org device", map[string]any{
		"device_id":     data.ID.ValueString(),
		"serial_number": data.SerialNumber.ValueString(),
	})

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
