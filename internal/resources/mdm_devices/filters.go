// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package mdm_devices

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/neilmartin83/terraform-provider-axm/internal/client"
	"github.com/neilmartin83/terraform-provider-axm/internal/common"
)

type filterKind int

const (
	// valueFilter takes one string.
	valueFilter filterKind = iota
	// flagFilter is a Boolean.
	flagFilter
	// dateRangeFilter, stringRangeFilter and intRangeFilter take Apple's GT, GTE, LT and LTE operators on a date-time, a version and a whole number.
	dateRangeFilter
	stringRangeFilter
	intRangeFilter
)

// filterSpec describes one filter argument: the Terraform attribute, the name Apple gives it inside filter[...], and how it is typed. allowed lists the values Apple documents for an enum filter.
type filterSpec struct {
	attr        string
	param       string
	kind        filterKind
	allowed     []string
	description string
}

// The values Apple documents for each enum filter at https://developer.apple.com/documentation/applebusinessapi/get-mdm-devices.
var (
	productFamilies = []string{"PRODUCT_FAMILY_UNKNOWN", "PRODUCT_FAMILY_IPAD", "PRODUCT_FAMILY_IPOD", "PRODUCT_FAMILY_IPHONE", "PRODUCT_FAMILY_APPLE_TV", "PRODUCT_FAMILY_MAC", "PRODUCT_FAMILY_WATCH", "PRODUCT_FAMILY_VISION"}
	platforms       = []string{"PLATFORM_MACOS", "PLATFORM_IOS", "PLATFORM_TVOS", "PLATFORM_VISIONOS"}
	enrollmentTypes = []string{"ORGO", "UAORGO", "BYOD"}
)

/*
filterSpecs is every filter GET /v1/mdmDevices documents (Apple Business API 2.9). The schema, the reader and the query parameters all come from this table.

Every filter takes a single value, sent as it is: Apple documents comma-separated lists for orgDevices only, and model identifiers such as Mac15,6 contain commas.

Not exposed: the bare filter[lastCheckIn], filter[lastEnrollment], filter[availableDeviceCapacityInBytes] and filter[deviceCapacityInBytes], which match one exact value. A range with gte and lte set to the same value does the same. The Boolean filters take one Boolean, not a list.
*/
var filterSpecs = []filterSpec{
	{attr: "serial_number", param: "serialNumber", kind: valueFilter, description: "Only return the device with this serial number."},
	{attr: "device_name", param: "deviceName", kind: valueFilter, description: "Only return devices with this name."},
	{attr: "product_family", param: "productFamily", kind: valueFilter, allowed: productFamilies, description: "Only return devices of this product family: PRODUCT_FAMILY_UNKNOWN, PRODUCT_FAMILY_IPAD, PRODUCT_FAMILY_IPOD, PRODUCT_FAMILY_IPHONE, PRODUCT_FAMILY_APPLE_TV, PRODUCT_FAMILY_MAC, PRODUCT_FAMILY_WATCH or PRODUCT_FAMILY_VISION."},
	{attr: "model_name", param: "modelName", kind: valueFilter, description: "Only return devices with this marketing model name, such as MacBook Pro."},
	{attr: "model", param: "model", kind: valueFilter, description: "Only return devices with this model identifier, such as Mac15,6. The value is sent to Apple as it is."},
	{attr: "os_version", param: "osVersion", kind: valueFilter, description: "Only return devices running exactly this operating system version. Apple uses the same query parameter for `os_version_range` and does not document what happens when both are set."},
	{attr: "platform", param: "platform", kind: valueFilter, allowed: platforms, description: "Only return devices on this platform: PLATFORM_MACOS, PLATFORM_IOS, PLATFORM_TVOS or PLATFORM_VISIONOS."},
	{attr: "device_capacity", param: "deviceCapacity", kind: valueFilter, description: "Only return devices with this storage capacity, as Apple writes it, such as 512GB."},
	{attr: "enrollment_type", param: "enrollmentType", kind: valueFilter, allowed: enrollmentTypes, description: "Only return devices with this enrollment type: ORGO, UAORGO or BYOD. Values are case-sensitive."},
	{attr: "udid", param: "udid", kind: valueFilter, description: "Only return devices with this unique device identifier (UDID)."},
	{attr: "build_version", param: "buildVersion", kind: valueFilter, description: "Only return devices running this operating system build version."},
	{attr: "bundle_id", param: "bundleId", kind: valueFilter, description: "Only return devices with an app installed that has this bundle identifier. Apple does not document whether `app_name`, `app_version` and `app_version_range` must then match the same app or may match different apps on the device."},
	{attr: "app_name", param: "appName", kind: valueFilter, description: "Only return devices with an app installed that has this name."},
	{attr: "app_version", param: "appVersion", kind: valueFilter, description: "Only return devices with an app installed that has exactly this version. Apple uses the same query parameter for `app_version_range` and does not document what happens when both are set."},
	{attr: "os_version_is_release", param: "osVersionIsRelease", kind: flagFilter, description: "Only return devices whose operating system version is (true) or is not (false) a release version."},
	{attr: "is_supervised", param: "isSupervised", kind: flagFilter, description: "Only return devices that are (true) or are not (false) supervised."},
	{attr: "is_apple_silicon", param: "isAppleSilicon", kind: flagFilter, description: "Only return devices that do (true) or do not (false) use Apple silicon."},
	{attr: "is_multi_user", param: "isMultiUser", kind: flagFilter, description: "Only return devices that are (true) or are not (false) in multi-user mode."},
	{attr: "is_system_integrity_protection_enabled", param: "isSystemIntegrityProtectionEnabled", kind: flagFilter, description: "Only return devices with System Integrity Protection enabled (true) or disabled (false)."},
	{attr: "is_firewall_enabled", param: "isFirewallEnabled", kind: flagFilter, description: "Only return devices with the firewall enabled (true) or disabled (false)."},
	{attr: "is_file_vault_enabled", param: "isFileVaultEnabled", kind: flagFilter, description: "Only return devices with FileVault enabled (true) or disabled (false)."},
	{attr: "os_version_range", param: "osVersion", kind: stringRangeFilter, description: "Only return devices whose operating system version is within this range, such as `gte = \"15.0\"`. Apple does not document whether it compares versions numerically (9.3.5 below 15.0) or as text."},
	{attr: "last_check_in", param: "lastCheckIn", kind: dateRangeFilter, description: "Only return devices that last checked in within this range."},
	{attr: "last_enrollment", param: "lastEnrollment", kind: dateRangeFilter, description: "Only return devices that last enrolled within this range."},
	{attr: "available_device_capacity_in_bytes", param: "availableDeviceCapacityInBytes", kind: intRangeFilter, description: "Only return devices whose available storage, in bytes, is within this range."},
	{attr: "device_capacity_in_bytes", param: "deviceCapacityInBytes", kind: intRangeFilter, description: "Only return devices whose total storage, in bytes, is within this range."},
	{attr: "app_version_range", param: "appVersion", kind: stringRangeFilter, description: "Only return devices with an app installed whose version is within this range."},
}

// filterAttributes is the schema of every filter argument.
func filterAttributes() map[string]schema.Attribute {
	attrs := make(map[string]schema.Attribute, len(filterSpecs))
	for _, f := range filterSpecs {
		switch f.kind {
		case valueFilter:
			attrs[f.attr] = common.StringFilterAttribute(f.description, f.allowed)
		case flagFilter:
			attrs[f.attr] = schema.BoolAttribute{Optional: true, Description: f.description}
		case dateRangeFilter:
			attrs[f.attr] = common.DateRangeAttribute(f.description)
		case stringRangeFilter:
			attrs[f.attr] = common.StringRangeAttribute(f.description)
		case intRangeFilter:
			attrs[f.attr] = common.Int64RangeAttribute(f.description)
		}
	}
	return attrs
}

// readFilter builds the client filter from the configuration. Filters that are not configured are left out.
func readFilter(ctx context.Context, config tfsdk.Config) (client.MdmDeviceFilter, diag.Diagnostics) {
	var diags diag.Diagnostics
	filter := client.MdmDeviceFilter{Values: map[string]string{}, Flags: map[string]bool{}, Ranges: map[string]client.Range{}}
	// osVersion and appVersion have both an exact filter and a range: Values and Ranges are separate maps, so they don't collide.
	for _, f := range filterSpecs {
		p := path.Root(f.attr)
		switch f.kind {
		case valueFilter:
			var v types.String
			diags.Append(config.GetAttribute(ctx, p, &v)...)
			if !v.IsNull() && !v.IsUnknown() {
				filter.Values[f.param] = v.ValueString()
			}
		case flagFilter:
			var b types.Bool
			diags.Append(config.GetAttribute(ctx, p, &b)...)
			if !b.IsNull() && !b.IsUnknown() {
				filter.Flags[f.param] = b.ValueBool()
			}
		case dateRangeFilter, stringRangeFilter, intRangeFilter:
			var obj types.Object
			diags.Append(config.GetAttribute(ctx, p, &obj)...)
			var r client.Range
			var d diag.Diagnostics
			if f.kind == intRangeFilter {
				r, d = common.ToInt64Range(ctx, obj)
			} else {
				r, d = common.ToRange(ctx, obj)
			}
			diags.Append(d...)
			filter.Ranges[f.param] = r
		}
	}
	return filter, diags
}
