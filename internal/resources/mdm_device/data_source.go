// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package mdm_device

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

var _ datasource.DataSource = &MdmDeviceDataSource{}

// NewMdmDeviceDataSource returns a new data source for a single MDM-enrolled device.
func NewMdmDeviceDataSource() datasource.DataSource {
	return &MdmDeviceDataSource{}
}

// MdmDeviceDataSource defines the data source implementation.
type MdmDeviceDataSource struct {
	client *client.Client
}

// MdmDeviceDataSourceModel describes the data source data model.
type MdmDeviceDataSourceModel struct {
	ID                   types.String   `tfsdk:"id"`
	Timeouts             timeouts.Value `tfsdk:"timeouts"`
	Type                 types.String   `tfsdk:"type"`
	BluetoothMacAddress  types.String   `tfsdk:"bluetooth_mac_address"`
	DeviceEraseStatus    types.String   `tfsdk:"device_erase_status"`
	DeviceLockStatus     types.String   `tfsdk:"device_lock_status"`
	DeviceModel          types.String   `tfsdk:"device_model"`
	DeviceName           types.String   `tfsdk:"device_name"`
	EthernetMacAddress   types.String   `tfsdk:"ethernet_mac_address"`
	IMEI                 []types.String `tfsdk:"imei"`
	IsFileVaultEnabled   types.Bool     `tfsdk:"is_file_vault_enabled"`
	IsFirewallEnabled    types.Bool     `tfsdk:"is_firewall_enabled"`
	LastCheckInDateTime  types.String   `tfsdk:"last_check_in_date_time"`
	LostModeStatus       types.String   `tfsdk:"lost_mode_status"`
	MEID                 []types.String `tfsdk:"meid"`
	OsVersion            types.String   `tfsdk:"os_version"`
	Platform             types.String   `tfsdk:"platform"`
	SerialNumber         types.String   `tfsdk:"serial_number"`
	StorageFreeCapacity  types.Int64    `tfsdk:"storage_free_capacity"`
	StorageTotalCapacity types.Int64    `tfsdk:"storage_total_capacity"`
	WifiMacAddress       types.String   `tfsdk:"wifi_mac_address"`

	UDID                               types.String        `tfsdk:"udid"`
	BuildVersion                       types.String        `tfsdk:"build_version"`
	IsSupervised                       types.Bool          `tfsdk:"is_supervised"`
	IsAppleSilicon                     types.Bool          `tfsdk:"is_apple_silicon"`
	IsMultiUser                        types.Bool          `tfsdk:"is_multi_user"`
	IsSystemIntegrityProtectionEnabled types.Bool          `tfsdk:"is_system_integrity_protection_enabled"`
	IsUserApprovedMdm                  types.Bool          `tfsdk:"is_user_approved_mdm"`
	IsDeclarativeManagementEnabled     types.Bool          `tfsdk:"is_declarative_management_enabled"`
	LastEnrollment                     types.String        `tfsdk:"last_enrollment"`
	DeviceCapacityInBytes              types.Int64         `tfsdk:"device_capacity_in_bytes"`
	AvailableDeviceCapacityInBytes     types.Int64         `tfsdk:"available_device_capacity_in_bytes"`
	InstalledApps                      []InstalledAppModel `tfsdk:"installed_apps"`
}

// InstalledAppModel describes an app installed on the device.
type InstalledAppModel struct {
	BundleID        types.String `tfsdk:"bundle_id"`
	AppName         types.String `tfsdk:"app_name"`
	AppVersion      types.String `tfsdk:"app_version"`
	InstallState    types.String `tfsdk:"install_state"`
	UpdateAvailable types.Bool   `tfsdk:"update_available"`
}

func (d *MdmDeviceDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_mdm_device"
}

func (d *MdmDeviceDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Fetches the details of one device enrolled in Apple Business's built-in device management (the `APPLE_MDM` server), such as its operating system, security settings and installed apps. Devices managed by a third-party MDM server are not covered; `axm_org_device` reads any device in the organization. Apple's built-in device management was not available for live testing, so this data source has been checked only against Apple's documentation.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Required:    true,
				Description: "The device's ID in Apple's built-in device management. Apple's examples show it equal to the serial number, which has not been checked against a live device, so look it up with `axm_mdm_devices` (for example with its `serial_number` filter) rather than assuming.",
			},
			"timeouts": common.DataSourceTimeouts(ctx),
			"type": schema.StringAttribute{
				Computed:    true,
				Description: "The resource type. Always `mdmDeviceDetails`.",
			},
			"bluetooth_mac_address": schema.StringAttribute{
				Computed:    true,
				Description: "The Bluetooth MAC address of the device.",
			},
			"device_erase_status": schema.StringAttribute{
				Computed:    true,
				Description: "The erase status of the device: `NOT_ERASED` or `ERASED`.",
			},
			"device_lock_status": schema.StringAttribute{
				Computed:    true,
				Description: "The lock status of the device: `LOCKED` or `UNLOCKED`.",
			},
			"device_model": schema.StringAttribute{
				Computed:    true,
				Description: "The model of the device.",
			},
			"device_name": schema.StringAttribute{
				Computed:    true,
				Description: "The name of the device.",
			},
			"ethernet_mac_address": schema.StringAttribute{
				Computed:    true,
				Description: "The Ethernet MAC address of the device.",
			},
			"imei": schema.ListAttribute{
				ElementType: types.StringType,
				Computed:    true,
				Description: "The IMEI numbers of the device.",
			},
			"is_file_vault_enabled": schema.BoolAttribute{
				Computed:    true,
				Description: "A Boolean value indicating whether FileVault is enabled on the device.",
			},
			"is_firewall_enabled": schema.BoolAttribute{
				Computed:    true,
				Description: "A Boolean value indicating whether the firewall is enabled on the device.",
			},
			"last_check_in_date_time": schema.StringAttribute{
				Computed:    true,
				Description: "The date and time the device last checked in.",
			},
			"lost_mode_status": schema.StringAttribute{
				Computed:    true,
				Description: "The Lost Mode status of the device: `ENABLED` or `DISABLED`.",
			},
			"meid": schema.ListAttribute{
				ElementType: types.StringType,
				Computed:    true,
				Description: "The Mobile Equipment Identifier numbers of the device.",
			},
			"os_version": schema.StringAttribute{
				Computed:    true,
				Description: "The operating system version of the device.",
			},
			"platform": schema.StringAttribute{
				Computed:    true,
				Description: "The platform of the device: `PLATFORM_MACOS`, `PLATFORM_IOS` (iOS and iPadOS), `PLATFORM_TVOS` or `PLATFORM_VISIONOS`.",
			},
			"serial_number": schema.StringAttribute{
				Computed:    true,
				Description: "The serial number of the device.",
			},
			"storage_free_capacity": schema.Int64Attribute{
				Computed:           true,
				Description:        "The free storage capacity of the device, in gigabytes. Deprecated by Apple: use `available_device_capacity_in_bytes`.",
				DeprecationMessage: "Apple deprecated this attribute: use available_device_capacity_in_bytes.",
			},
			"storage_total_capacity": schema.Int64Attribute{
				Computed:           true,
				Description:        "The total storage capacity of the device, in gigabytes. Deprecated by Apple: use `device_capacity_in_bytes`.",
				DeprecationMessage: "Apple deprecated this attribute: use device_capacity_in_bytes.",
			},
			"wifi_mac_address": schema.StringAttribute{
				Computed:    true,
				Description: "The Wi-Fi MAC address of the device.",
			},
			"udid": schema.StringAttribute{
				Computed:    true,
				Description: "The unique device identifier (UDID) of the device.",
			},
			"build_version": schema.StringAttribute{
				Computed:    true,
				Description: "The build version of the device's operating system.",
			},
			"is_supervised": schema.BoolAttribute{
				Computed:    true,
				Description: "A Boolean value indicating whether the device is supervised.",
			},
			"is_apple_silicon": schema.BoolAttribute{
				Computed:    true,
				Description: "A Boolean value indicating whether the device uses Apple silicon.",
			},
			"is_multi_user": schema.BoolAttribute{
				Computed:    true,
				Description: "A Boolean value indicating whether the device is in multi-user mode.",
			},
			"is_system_integrity_protection_enabled": schema.BoolAttribute{
				Computed:    true,
				Description: "A Boolean value indicating whether System Integrity Protection is enabled on the device.",
			},
			"is_user_approved_mdm": schema.BoolAttribute{
				Computed:    true,
				Description: "A Boolean value indicating whether the device has user-approved MDM enrollment.",
			},
			"is_declarative_management_enabled": schema.BoolAttribute{
				Computed:    true,
				Description: "A Boolean value indicating whether declarative management is enabled on the device.",
			},
			"last_enrollment": schema.StringAttribute{
				Computed:    true,
				Description: "The date and time of the device's last enrollment.",
			},
			"device_capacity_in_bytes": schema.Int64Attribute{
				Computed:    true,
				Description: "The total storage capacity of the device, in bytes.",
			},
			"available_device_capacity_in_bytes": schema.Int64Attribute{
				Computed:    true,
				Description: "The available storage capacity of the device, in bytes.",
			},
			"installed_apps": schema.ListNestedAttribute{
				Computed:    true,
				Description: "The apps installed on the device. Apple returns at most 100.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"bundle_id": schema.StringAttribute{
							Computed:    true,
							Description: "The bundle identifier of the app.",
						},
						"app_name": schema.StringAttribute{
							Computed:    true,
							Description: "The name of the app. This is null for custom apps and in-house apps.",
						},
						"app_version": schema.StringAttribute{
							Computed:    true,
							Description: "The version of the app.",
						},
						"install_state": schema.StringAttribute{
							Computed:    true,
							Description: "The installation state of the app.",
						},
						"update_available": schema.BoolAttribute{
							Computed:    true,
							Description: "A Boolean value indicating whether an update is available for the app.",
						},
					},
				},
			},
		},
	}
}

func (d *MdmDeviceDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	c, diags := common.ConfigureClient(req.ProviderData, "Data Source")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	d.client = c
}

func (d *MdmDeviceDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data MdmDeviceDataSourceModel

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

	detail, err := d.client.GetMdmDeviceDetail(readCtx, data.ID.ValueString(), nil)

	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to Read MDM Device",
			err.Error(),
		)
		return
	}

	data.ID = types.StringValue(detail.ID)
	data.Type = types.StringValue(detail.Type)
	data.BluetoothMacAddress = types.StringValue(detail.Attributes.BluetoothMacAddress)
	data.DeviceEraseStatus = types.StringValue(detail.Attributes.DeviceEraseStatus)
	data.DeviceLockStatus = types.StringValue(detail.Attributes.DeviceLockStatus)
	data.DeviceModel = types.StringValue(detail.Attributes.DeviceModel)
	data.DeviceName = types.StringValue(detail.Attributes.DeviceName)
	data.EthernetMacAddress = types.StringValue(detail.Attributes.EthernetMacAddress)
	data.IMEI = common.StringsToTypesStrings(detail.Attributes.IMEI)
	data.IsFileVaultEnabled = types.BoolPointerValue(detail.Attributes.IsFileVaultEnabled)
	data.IsFirewallEnabled = types.BoolPointerValue(detail.Attributes.IsFirewallEnabled)
	data.LastCheckInDateTime = types.StringValue(detail.Attributes.LastCheckInDateTime)
	data.LostModeStatus = types.StringValue(detail.Attributes.LostModeStatus)
	data.MEID = common.StringsToTypesStrings(detail.Attributes.MEID)
	data.OsVersion = types.StringValue(detail.Attributes.OsVersion)
	data.Platform = types.StringValue(detail.Attributes.Platform)
	data.SerialNumber = types.StringValue(detail.Attributes.SerialNumber)
	data.StorageFreeCapacity = types.Int64PointerValue(detail.Attributes.StorageFreeCapacity)
	data.StorageTotalCapacity = types.Int64PointerValue(detail.Attributes.StorageTotalCapacity)
	data.WifiMacAddress = types.StringValue(detail.Attributes.WifiMacAddress)
	data.UDID = types.StringValue(detail.Attributes.UDID)
	data.BuildVersion = types.StringValue(detail.Attributes.BuildVersion)
	data.IsSupervised = types.BoolPointerValue(detail.Attributes.IsSupervised)
	data.IsAppleSilicon = types.BoolPointerValue(detail.Attributes.IsAppleSilicon)
	data.IsMultiUser = types.BoolPointerValue(detail.Attributes.IsMultiUser)
	data.IsSystemIntegrityProtectionEnabled = types.BoolPointerValue(detail.Attributes.IsSystemIntegrityProtectionEnabled)
	data.IsUserApprovedMdm = types.BoolPointerValue(detail.Attributes.IsUserApprovedMdm)
	data.IsDeclarativeManagementEnabled = types.BoolPointerValue(detail.Attributes.IsDeclarativeManagementEnabled)
	data.LastEnrollment = types.StringValue(detail.Attributes.LastEnrollment)
	data.DeviceCapacityInBytes = types.Int64PointerValue(detail.Attributes.DeviceCapacityInBytes)
	data.AvailableDeviceCapacityInBytes = types.Int64PointerValue(detail.Attributes.AvailableDeviceCapacityInBytes)
	data.InstalledApps = make([]InstalledAppModel, 0, len(detail.Attributes.InstalledApps))
	for _, app := range detail.Attributes.InstalledApps {
		data.InstalledApps = append(data.InstalledApps, InstalledAppModel{
			BundleID:        types.StringValue(app.BundleID),
			AppName:         nullIfEmpty(app.AppName),
			AppVersion:      types.StringValue(app.AppVersion),
			InstallState:    types.StringValue(app.InstallState),
			UpdateAvailable: types.BoolPointerValue(app.UpdateAvailable),
		})
	}

	tflog.Debug(ctx, "Read MDM device", map[string]any{
		"device_id": data.ID.ValueString(),
	})

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

// nullIfEmpty maps the empty string to null, which is how Apple reports an app name it does not have.
func nullIfEmpty(v string) types.String {
	if v == "" {
		return types.StringNull()
	}
	return types.StringValue(v)
}
