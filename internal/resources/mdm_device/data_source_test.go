// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package mdm_device_test

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	dsschema "github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/neilmartin83/terraform-provider-axm/internal/acctest"
	"github.com/neilmartin83/terraform-provider-axm/internal/fakeapple"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/mdm_device"
)

func TestMdmDeviceDataSourceMetadata(t *testing.T) {
	ds := mdm_device.NewMdmDeviceDataSource()
	resp := datasource.MetadataResponse{}
	ds.Metadata(context.Background(), datasource.MetadataRequest{ProviderTypeName: "axm"}, &resp)

	if resp.TypeName != "axm_mdm_device" {
		t.Errorf("expected TypeName %q, got %q", "axm_mdm_device", resp.TypeName)
	}
}

func TestMdmDeviceDataSourceSchema(t *testing.T) {
	ds := mdm_device.NewMdmDeviceDataSource()
	resp := datasource.SchemaResponse{}
	ds.Schema(context.Background(), datasource.SchemaRequest{}, &resp)

	if resp.Schema.Description == "" {
		t.Error("expected non-empty schema Description")
	}

	requiredAttrs := []string{"id"}
	for _, name := range requiredAttrs {
		attr, ok := resp.Schema.Attributes[name]
		if !ok {
			t.Errorf("attribute %q not found", name)
			continue
		}
		if !attr.IsRequired() {
			t.Errorf("expected attribute %q to be Required", name)
		}
	}

	computedAttrs := []string{
		"type", "bluetooth_mac_address", "device_erase_status", "device_lock_status",
		"device_model", "device_name", "ethernet_mac_address", "is_file_vault_enabled",
		"is_firewall_enabled", "last_check_in_date_time", "lost_mode_status",
		"os_version", "platform", "serial_number", "storage_free_capacity",
		"storage_total_capacity", "wifi_mac_address",
		"udid", "build_version", "is_supervised", "is_apple_silicon", "is_multi_user",
		"is_system_integrity_protection_enabled", "is_user_approved_mdm", "is_declarative_management_enabled",
		"last_enrollment", "device_capacity_in_bytes", "available_device_capacity_in_bytes", "installed_apps",
	}
	for _, name := range computedAttrs {
		attr, ok := resp.Schema.Attributes[name]
		if !ok {
			t.Errorf("attribute %q not found", name)
			continue
		}
		if !attr.IsComputed() {
			t.Errorf("expected attribute %q to be Computed", name)
		}
	}

	listAttrs := []string{"imei", "meid"}
	for _, name := range listAttrs {
		attr, ok := resp.Schema.Attributes[name]
		if !ok {
			t.Errorf("attribute %q not found", name)
			continue
		}
		listAttr, ok := attr.(dsschema.ListAttribute)
		if !ok {
			t.Errorf("expected attribute %q to be a ListAttribute", name)
			continue
		}
		if listAttr.ElementType != types.StringType {
			t.Errorf("expected attribute %q ElementType to be StringType", name)
		}
	}
}

func TestAccMdmDeviceDataSource(t *testing.T) {
	deviceID := os.Getenv("AXM_TEST_ADM_DEVICE_ID")
	if deviceID == "" {
		t.Skip("AXM_TEST_ADM_DEVICE_ID must be set for this test")
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheck(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`data "axm_mdm_device" "test" { id = %q }`, deviceID),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.axm_mdm_device.test", "id", deviceID),
					resource.TestCheckResourceAttrSet("data.axm_mdm_device.test", "serial_number"),
					resource.TestCheckResourceAttrSet("data.axm_mdm_device.test", "device_model"),
				),
			},
		},
	})
}

const dsName = "data.axm_mdm_device.test"

func seedDevice(t *testing.T) {
	t.Helper()
	s := fakeapple.New(t)
	s.AddMdmDevice(fakeapple.MdmDevice{
		SerialNumber: "MAC1", DeviceName: "Work Mac", ProductFamily: "PRODUCT_FAMILY_MAC", Model: "Mac15,6", ModelName: "MacBook Pro", DeviceCapacity: "512GB",
		OsVersion: "15.1", BuildVersion: "24B83", Platform: "PLATFORM_MACOS", UDID: "00008112-001A",
		IsSupervised: true, IsAppleSilicon: true, IsUserApprovedMdm: true, IsFileVaultEnabled: true,
		LastCheckInDateTime: "2025-06-01T00:00:00Z", LastEnrollment: "2025-01-02T03:04:05Z",
		DeviceCapacityInBytes: 512_000_000_000, AvailableDeviceCapacityInBytes: 200_000_000_000,
		DeviceLockStatus: "UNLOCKED", DeviceEraseStatus: "NOT_ERASED",
		InstalledApps: []fakeapple.MdmInstalledApp{
			{BundleID: "com.apple.Safari", AppName: "Safari", AppVersion: "18.1", InstallState: "INSTALLED"},
			{BundleID: "com.example.inhouse", AppVersion: "1.0", InstallState: "INSTALLED", UpdateAvailable: true},
		},
	})
	s.AddMdmDevice(fakeapple.MdmDevice{SerialNumber: "PAD1", DeviceName: "Old iPad", Platform: "PLATFORM_IOS"})
	acctest.UseFake(t, s)
}

// TestMdmDeviceDetailFields checks the 2.9 detail attributes come through, including every installed app Apple returns for the device.
func TestMdmDeviceDetailFields(t *testing.T) {
	seedDevice(t)
	str := func(attr, v string) statecheck.StateCheck {
		return statecheck.ExpectKnownValue(dsName, tfjsonpath.New(attr), knownvalue.StringExact(v))
	}
	flag := func(attr string, v bool) statecheck.StateCheck {
		return statecheck.ExpectKnownValue(dsName, tfjsonpath.New(attr), knownvalue.Bool(v))
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config: `data "axm_mdm_device" "test" { id = "MAC1" }`,
			ConfigStateChecks: []statecheck.StateCheck{
				str("udid", "00008112-001A"),
				str("build_version", "24B83"),
				str("last_enrollment", "2025-01-02T03:04:05.000Z"),
				str("device_model", "MacBook Pro"),
				flag("is_supervised", true),
				flag("is_apple_silicon", true),
				flag("is_multi_user", false),
				flag("is_system_integrity_protection_enabled", false),
				flag("is_user_approved_mdm", true),
				flag("is_declarative_management_enabled", false),
				statecheck.ExpectKnownValue(dsName, tfjsonpath.New("device_capacity_in_bytes"), knownvalue.Int64Exact(512_000_000_000)),
				statecheck.ExpectKnownValue(dsName, tfjsonpath.New("available_device_capacity_in_bytes"), knownvalue.Int64Exact(200_000_000_000)),
				statecheck.ExpectKnownValue(dsName, tfjsonpath.New("storage_total_capacity"), knownvalue.Int64Exact(512)),
				statecheck.ExpectKnownValue(dsName, tfjsonpath.New("installed_apps"), knownvalue.ListExact([]knownvalue.Check{
					knownvalue.ObjectExact(map[string]knownvalue.Check{
						"bundle_id": knownvalue.StringExact("com.apple.Safari"), "app_name": knownvalue.StringExact("Safari"), "app_version": knownvalue.StringExact("18.1"),
						"install_state": knownvalue.StringExact("INSTALLED"), "update_available": knownvalue.Bool(false),
					}),
					knownvalue.ObjectExact(map[string]knownvalue.Check{
						"bundle_id": knownvalue.StringExact("com.example.inhouse"), "app_name": knownvalue.Null(), "app_version": knownvalue.StringExact("1.0"),
						"install_state": knownvalue.StringExact("INSTALLED"), "update_available": knownvalue.Bool(true),
					}),
				})),
			},
		}},
	})
}

// TestMdmDeviceWithoutApps checks a device with no installed apps gives an empty list rather than an error.
func TestMdmDeviceWithoutApps(t *testing.T) {
	seedDevice(t)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config: `data "axm_mdm_device" "test" { id = "PAD1" }`,
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(dsName, tfjsonpath.New("installed_apps"), knownvalue.ListSizeExact(0)),
			},
		}},
	})
}

func TestMdmDeviceNotFound(t *testing.T) {
	seedDevice(t)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config:      `data "axm_mdm_device" "test" { id = "NOPE" }`,
			ExpectError: regexp.MustCompile(`(?i)not found|does not exist`),
		}},
	})
}
