// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package org_devices

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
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
	SerialNumber       types.String     `tfsdk:"serial_number"`
	ProductFamily      types.String     `tfsdk:"product_family"`
	PurchaseSourceType types.String     `tfsdk:"purchase_source_type"`
	OrderNumber        types.String     `tfsdk:"order_number"`
	Status             types.String     `tfsdk:"status"`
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
		Description: "Fetches the list of devices from Apple Business or School Manager, optionally narrowed with filters. Filters combine with AND.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "Identifier of the data source: a hash of the filter values, so it is the same for the same filters.",
				Computed:    true,
			},
			"timeouts": timeouts.Attributes(ctx),
			"serial_number": schema.StringAttribute{
				Optional:    true,
				Description: "Only return the device with this serial number.",
			},
			"product_family": schema.StringAttribute{
				Optional:    true,
				Description: "Only return devices of this product family: Mac, iPhone, iPad, iPod, AppleTV, Watch or Vision.",
				Validators:  []validator.String{enumValidator(productFamilies)},
			},
			"purchase_source_type": schema.StringAttribute{
				Optional:    true,
				Description: "Only return devices bought from this kind of purchase source: APPLE, RESELLER or MANUALLY_ADDED.",
				Validators:  []validator.String{enumValidator(purchaseSourceTypes)},
			},
			"order_number": schema.StringAttribute{
				Optional:    true,
				Description: "Only return devices from this order number.",
			},
			"status": schema.StringAttribute{
				Optional:    true,
				Description: "Only return devices with this assignment status: ASSIGNED or UNASSIGNED.",
				Validators:  []validator.String{enumValidator(deviceStatuses)},
			},
			"added_to_org_date_time": dateRangeAttribute("Only return devices added to the organization within this range."),
			"order_date_time":        dateRangeAttribute("Only return devices ordered within this range."),
			"devices": schema.ListNestedAttribute{
				Description: "List of org devices.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							Required:    true,
							Description: "The opaque resource ID that uniquely identifies the resource.",
						},
						"type": schema.StringAttribute{
							Computed:    true,
							Description: "The type of the device.",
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
							Description: "The date and time the device was released from an organization. This will be null if the device hasn't been released. Currently only querying by a single device is supported. Batch device queries aren't currently supported for this property.",
						},
						"updated_date_time": schema.StringAttribute{
							Computed:    true,
							Description: "The date and time of the most-recent update for the device.",
						},
						"device_model": schema.StringAttribute{
							Computed:    true,
							Description: "The model name.",
						},
						"product_family": schema.StringAttribute{
							Computed:    true,
							Description: "The device's Apple product family: iPhone, iPad,Mac, AppleTV, Watch, or Vision.",
						},
						"product_type": schema.StringAttribute{
							Computed:    true,
							Description: "The device's product type: (examples: iPhone14,3, iPad13,4, MacBookPro14,2).",
						},
						"device_capacity": schema.StringAttribute{
							Computed:    true,
							Description: "The capacity of the device.",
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
							Description: "The device's status: ASSIGNED or UNASSIGNED. If ASSIGNED, use a separate API to get the information of the assigned server.",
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
							Description: "The device's EID (if available).",
						},
						"purchase_source_id": schema.StringAttribute{
							Computed:    true,
							Description: "The unique ID of the purchase source type: Apple Customer Number or Reseller Number.",
						},
						"purchase_source_type": schema.StringAttribute{
							Computed:    true,
							Description: "The type of the purchase source.",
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
							Description: "The device's current device management service migration state, if a migration has been requested.",
						},
						"mdm_migration_deadline_date_time": schema.StringAttribute{
							Computed:    true,
							Description: "The deadline, in ISO 8601 format, by which the device needs to complete its device management service migration, if a migration has been requested.",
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

	filter := client.OrgDeviceFilter{
		SerialNumber:       data.SerialNumber.ValueString(),
		ProductFamily:      data.ProductFamily.ValueString(),
		PurchaseSourceType: data.PurchaseSourceType.ValueString(),
		OrderNumber:        data.OrderNumber.ValueString(),
		Status:             data.Status.ValueString(),
	}
	var rangeDiags diag.Diagnostics
	filter.AddedToOrgDateTime, rangeDiags = toDateTimeRange(ctx, data.AddedToOrgDateTime)
	resp.Diagnostics.Append(rangeDiags...)
	filter.OrderDateTime, rangeDiags = toDateTimeRange(ctx, data.OrderDateTime)
	resp.Diagnostics.Append(rangeDiags...)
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
