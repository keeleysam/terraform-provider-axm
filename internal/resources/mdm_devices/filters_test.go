// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package mdm_devices_test

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/neilmartin83/terraform-provider-axm/internal/acctest"
	"github.com/neilmartin83/terraform-provider-axm/internal/fakeapple"
)

const dsName = "data.axm_mdm_devices.test"

func filterConfig(body string) string {
	return fmt.Sprintf("data \"axm_mdm_devices\" \"test\" {\n%s\n}\n", body)
}

// fleet seeds four devices: two Macs, an iPhone and an old iPad. The iPad's OS version 9.3.5 sorts above 15.0 as a string, which only a numeric version comparison gets right.
func fleet(t *testing.T) *fakeapple.Server {
	t.Helper()
	s := fakeapple.New(t)
	s.AddMdmDevice(fakeapple.MdmDevice{
		SerialNumber: "MAC1", DeviceName: "Work Mac", EnrolledUserID: "user-1", ProductFamily: "PRODUCT_FAMILY_MAC", Model: "Mac15,6", ModelName: "MacBook Pro", DeviceCapacity: "512GB",
		OsVersion: "15.1", OsVersionIsRelease: true, BuildVersion: "24B83", Platform: "PLATFORM_MACOS", EnrollmentType: "ORGO", UDID: "U-MAC1",
		IsSupervised: true, IsAppleSilicon: true, IsSystemIntegrityProtectionEnabled: true, IsFirewallEnabled: true, IsFileVaultEnabled: true,
		LastCheckInDateTime: "2025-06-01T00:00:00Z", LastEnrollment: "2025-01-01T00:00:00Z", DeviceCapacityInBytes: 512_000_000_000, AvailableDeviceCapacityInBytes: 200_000_000_000,
		InstalledApps: []fakeapple.MdmInstalledApp{
			{BundleID: "com.apple.Safari", AppName: "Safari", AppVersion: "18.1", InstallState: "INSTALLED"},
			{BundleID: "com.apple.dt.Xcode", AppName: "Xcode", AppVersion: "16.0", InstallState: "INSTALLED"},
		},
	})
	s.AddMdmDevice(fakeapple.MdmDevice{
		SerialNumber: "MAC2", DeviceName: "Lab Mac", ProductFamily: "PRODUCT_FAMILY_MAC", Model: "Mac16,10", ModelName: "Mac mini", DeviceCapacity: "256GB",
		OsVersion: "14.7.2", OsVersionIsRelease: true, BuildVersion: "23H311", Platform: "PLATFORM_MACOS", EnrollmentType: "UAORGO", UDID: "U-MAC2",
		IsAppleSilicon: true, IsMultiUser: true,
		LastCheckInDateTime: "2025-03-01T00:00:00Z", LastEnrollment: "2024-06-01T00:00:00Z", DeviceCapacityInBytes: 256_000_000_000, AvailableDeviceCapacityInBytes: 100_000_000_000,
		InstalledApps: []fakeapple.MdmInstalledApp{{BundleID: "com.apple.Safari", AppName: "Safari", AppVersion: "17.6", InstallState: "INSTALLED"}},
	})
	s.AddMdmDevice(fakeapple.MdmDevice{
		SerialNumber: "PHONE1", DeviceName: "Sam's iPhone", ProductFamily: "PRODUCT_FAMILY_IPHONE", Model: "iPhone15,2", ModelName: "iPhone 14 Pro", DeviceCapacity: "128GB",
		OsVersion: "18.2", BuildVersion: "22C5125e", Platform: "PLATFORM_IOS", EnrollmentType: "BYOD", UDID: "U-PHONE1",
		LastCheckInDateTime: "2025-06-15T00:00:00Z", LastEnrollment: "2025-05-01T00:00:00Z", DeviceCapacityInBytes: 128_000_000_000, AvailableDeviceCapacityInBytes: 20_000_000_000,
		InstalledApps: []fakeapple.MdmInstalledApp{{BundleID: "com.tinyspeck.slackmacgap", AppName: "Slack", AppVersion: "24.5", InstallState: "INSTALLED"}},
	})
	s.AddMdmDevice(fakeapple.MdmDevice{
		SerialNumber: "PAD1", DeviceName: "Old iPad", ProductFamily: "PRODUCT_FAMILY_IPAD", Model: "iPad4,1", ModelName: "iPad Air", DeviceCapacity: "16GB",
		OsVersion: "9.3.5", OsVersionIsRelease: true, BuildVersion: "13G36", Platform: "PLATFORM_IOS", EnrollmentType: "ORGO", UDID: "U-PAD1", IsSupervised: true,
		LastCheckInDateTime: "2024-01-01T00:00:00Z", LastEnrollment: "2023-01-01T00:00:00Z", DeviceCapacityInBytes: 16_000_000_000, AvailableDeviceCapacityInBytes: 1_000_000_000,
	})
	acctest.UseFake(t, s)
	return s
}

func serialsCheck(serials ...string) []statecheck.StateCheck {
	checks := []statecheck.StateCheck{statecheck.ExpectKnownValue(dsName, tfjsonpath.New("devices"), knownvalue.ListSizeExact(len(serials)))}
	for i, serial := range serials {
		checks = append(checks, statecheck.ExpectKnownValue(dsName, tfjsonpath.New("devices").AtSliceIndex(i).AtMapKey("serial_number"), knownvalue.StringExact(serial)))
	}
	return checks
}

func TestMdmDevicesFilters(t *testing.T) {
	cases := []struct {
		name  string
		body  string
		want  []string
		query string
	}{
		{name: "no filter", body: ``, want: []string{"MAC1", "MAC2", "PHONE1", "PAD1"}},
		{name: "serial_number", body: `serial_number = "MAC2"`, want: []string{"MAC2"}, query: "filter[serialNumber]=MAC2"},
		{name: "device_name", body: `device_name = "Lab Mac"`, want: []string{"MAC2"}, query: "filter[deviceName]=Lab Mac"},
		{name: "product_family", body: `product_family = "PRODUCT_FAMILY_IPHONE"`, want: []string{"PHONE1"}, query: "filter[productFamily]=PRODUCT_FAMILY_IPHONE"},
		{name: "model_name", body: `model_name = "MacBook Pro"`, want: []string{"MAC1"}, query: "filter[modelName]=MacBook Pro"},
		{name: "model", body: `model = "Mac15,6"`, want: []string{"MAC1"}, query: "filter[model]=Mac15,6"},
		{name: "os_version", body: `os_version = "9.3.5"`, want: []string{"PAD1"}, query: "filter[osVersion]=9.3.5"},
		{name: "platform", body: `platform = "PLATFORM_IOS"`, want: []string{"PHONE1", "PAD1"}, query: "filter[platform]=PLATFORM_IOS"},
		{name: "device_capacity", body: `device_capacity = "128GB"`, want: []string{"PHONE1"}, query: "filter[deviceCapacity]=128GB"},
		{name: "enrollment_type", body: `enrollment_type = "UAORGO"`, want: []string{"MAC2"}, query: "filter[enrollmentType]=UAORGO"},
		{name: "udid", body: `udid = "U-MAC2"`, want: []string{"MAC2"}, query: "filter[udid]=U-MAC2"},
		{name: "build_version", body: `build_version = "22C5125e"`, want: []string{"PHONE1"}, query: "filter[buildVersion]=22C5125e"},
		{name: "bundle_id", body: `bundle_id = "com.apple.Safari"`, want: []string{"MAC1", "MAC2"}, query: "filter[bundleId]=com.apple.Safari"},
		{name: "app_name", body: `app_name = "Slack"`, want: []string{"PHONE1"}, query: "filter[appName]=Slack"},
		{name: "app_version", body: `app_version = "17.6"`, want: []string{"MAC2"}, query: "filter[appVersion]=17.6"},
		{name: "os_version_is_release", body: `os_version_is_release = false`, want: []string{"PHONE1"}, query: "filter[osVersionIsRelease]=false"},
		{name: "is_supervised true", body: `is_supervised = true`, want: []string{"MAC1", "PAD1"}, query: "filter[isSupervised]=true"},
		{name: "is_supervised false", body: `is_supervised = false`, want: []string{"MAC2", "PHONE1"}, query: "filter[isSupervised]=false"},
		{name: "is_apple_silicon", body: `is_apple_silicon = true`, want: []string{"MAC1", "MAC2"}, query: "filter[isAppleSilicon]=true"},
		{name: "is_multi_user", body: `is_multi_user = true`, want: []string{"MAC2"}, query: "filter[isMultiUser]=true"},
		{name: "is_system_integrity_protection_enabled", body: `is_system_integrity_protection_enabled = true`, want: []string{"MAC1"}, query: "filter[isSystemIntegrityProtectionEnabled]=true"},
		{name: "is_firewall_enabled", body: `is_firewall_enabled = true`, want: []string{"MAC1"}, query: "filter[isFirewallEnabled]=true"},
		{name: "is_file_vault_enabled", body: `is_file_vault_enabled = true`, want: []string{"MAC1"}, query: "filter[isFileVaultEnabled]=true"},
		{name: "os_version_range gte", body: `os_version_range = { gte = "15.0" }`, want: []string{"MAC1", "PHONE1"}, query: "filter[osVersion][GTE]=15.0"},
		{name: "os_version_range lt compares numerically", body: `os_version_range = { lt = "10" }`, want: []string{"PAD1"}, query: "filter[osVersion][LT]=10"},
		{name: "os_version_range gt and lte", body: `os_version_range = { gt = "14.7.2", lte = "15.1" }`, want: []string{"MAC1"}, query: "filter[osVersion][GT]=14.7.2&filter[osVersion][LTE]=15.1"},
		{name: "last_check_in", body: `last_check_in = { gt = "2025-04-01T00:00:00Z" }`, want: []string{"MAC1", "PHONE1"}, query: "filter[lastCheckIn][GT]=2025-04-01T00:00:00Z"},
		{name: "last_enrollment", body: `last_enrollment = { lte = "2024-06-01T00:00:00Z" }`, want: []string{"MAC2", "PAD1"}, query: "filter[lastEnrollment][LTE]=2024-06-01T00:00:00Z"},
		{name: "available_device_capacity_in_bytes", body: `available_device_capacity_in_bytes = { lt = 150000000000 }`, want: []string{"MAC2", "PHONE1", "PAD1"}, query: "filter[availableDeviceCapacityInBytes][LT]=150000000000"},
		{name: "device_capacity_in_bytes", body: `device_capacity_in_bytes = { gte = 200000000000, lte = 512000000000 }`, want: []string{"MAC1", "MAC2"}, query: "filter[deviceCapacityInBytes][GTE]=200000000000&filter[deviceCapacityInBytes][LTE]=512000000000"},
		{name: "app_version_range", body: `app_version_range = { gte = "18" }`, want: []string{"MAC1", "PHONE1"}, query: "filter[appVersion][GTE]=18"},
		{name: "combined", body: "platform = \"PLATFORM_MACOS\"\nis_supervised = false", want: []string{"MAC2"}, query: "filter[platform]=PLATFORM_MACOS&filter[isSupervised]=false"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := fleet(t)
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: acctest.ProviderFactories,
				Steps: []resource.TestStep{{
					Config:            filterConfig(tc.body),
					ConfigStateChecks: serialsCheck(tc.want...),
				}},
			})
			for _, want := range strings.FieldsFunc(tc.query, func(r rune) bool { return r == '&' }) {
				found := false
				for _, r := range s.Requests() {
					if r.Path != "/v1/mdmDevices" {
						continue
					}
					for key, values := range r.Query {
						for _, v := range values {
							if key+"="+v == want {
								found = true
							}
						}
					}
				}
				if !found {
					t.Errorf("no GET /v1/mdmDevices carried %s", want)
				}
			}
		})
	}
}

func TestMdmDevicesFilterValidation(t *testing.T) {
	cases := []struct {
		name string
		body string
		err  string
	}{
		{"product_family casing", `product_family = "PRODUCT_FAMILY_mac"`, `product_family`},
		{"product_family is the mdm spelling", `product_family = "Mac"`, `product_family`},
		{"bad family", `product_family = "Laptop"`, `Laptop`},
		{"a list is not accepted", `serial_number = ["MAC1"]`, `(?i)string`},
		{"platform", `platform = "macOS"`, `platform`},
		{"enrollment_type is case sensitive", `enrollment_type = "orgo"`, `enrollment_type`},
		{"empty serial number", `serial_number = ""`, `at least 1`},
		{"empty model", `model = ""`, `at least 1`},
		{"bad date", `last_check_in = { gt = "yesterday" }`, `RFC 3339`},
		{"empty range", `last_enrollment = {}`, `at least one`},
		{"empty version bound", `os_version_range = { gte = "" }`, `at least 1`},
		{"empty bytes range", `device_capacity_in_bytes = {}`, `at least one`},
		{"bytes bound is a number", `device_capacity_in_bytes = { gte = "big" }`, `(?i)number|int`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fleet(t)
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: acctest.ProviderFactories,
				Steps: []resource.TestStep{{
					Config:      filterConfig(tc.body),
					ExpectError: regexp.MustCompile(tc.err),
				}},
			})
		})
	}
}

// TestMdmDevicesFilterEnumsAreDocumented checks every value Apple documents for an enum filter at https://developer.apple.com/documentation/applebusinessapi/get-mdm-devices is accepted.
func TestMdmDevicesFilterEnumsAreDocumented(t *testing.T) {
	enums := map[string][]string{
		"product_family":  {"PRODUCT_FAMILY_UNKNOWN", "PRODUCT_FAMILY_IPAD", "PRODUCT_FAMILY_IPOD", "PRODUCT_FAMILY_IPHONE", "PRODUCT_FAMILY_APPLE_TV", "PRODUCT_FAMILY_MAC", "PRODUCT_FAMILY_WATCH", "PRODUCT_FAMILY_VISION"},
		"platform":        {"PLATFORM_MACOS", "PLATFORM_IOS", "PLATFORM_TVOS", "PLATFORM_VISIONOS"},
		"enrollment_type": {"ORGO", "UAORGO", "BYOD"},
	}
	for attr, values := range enums {
		t.Run(attr, func(t *testing.T) {
			fleet(t)
			for _, v := range values {
				resource.UnitTest(t, resource.TestCase{
					ProtoV6ProviderFactories: acctest.ProviderFactories,
					Steps:                    []resource.TestStep{{Config: filterConfig(fmt.Sprintf("%s = %q", attr, v))}},
				})
			}
		})
	}
}

// TestMdmDevicesSummaryFields checks the 2.9 summary attributes come through, including installed_app_count for a device with no apps.
func TestMdmDevicesSummaryFields(t *testing.T) {
	fleet(t)
	device := func(i int, attr string) tfjsonpath.Path {
		return tfjsonpath.New("devices").AtSliceIndex(i).AtMapKey(attr)
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config: filterConfig(``),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(dsName, device(0, "model"), knownvalue.StringExact("Mac15,6")),
				statecheck.ExpectKnownValue(dsName, device(0, "device_capacity"), knownvalue.StringExact("512GB")),
				statecheck.ExpectKnownValue(dsName, device(0, "installed_app_count"), knownvalue.Int64Exact(2)),
				statecheck.ExpectKnownValue(dsName, device(0, "enrolled_user_id"), knownvalue.StringExact("user-1")),
				statecheck.ExpectKnownValue(dsName, device(3, "installed_app_count"), knownvalue.Int64Exact(0)),
				statecheck.ExpectKnownValue(dsName, device(3, "model"), knownvalue.StringExact("iPad4,1")),
			},
		}},
	})
}

// TestMdmDevicesDeterministicID checks the id depends on the filter values only: the same filters give the same id, different filters give different ids.
func TestMdmDevicesDeterministicID(t *testing.T) {
	fleet(t)
	config := `
data "axm_mdm_devices" "a" {
  platform             = "PLATFORM_MACOS"
  is_supervised        = true
  os_version_range     = { gte = "15.0" }
}
data "axm_mdm_devices" "b" {
  os_version_range     = { gte = "15.0" }
  is_supervised        = true
  platform             = "PLATFORM_MACOS"
}
data "axm_mdm_devices" "c" {
  is_supervised = false
}
data "axm_mdm_devices" "none" {}
`
	ids := map[string]string{}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config: config,
			Check: func(s *terraform.State) error {
				for _, n := range []string{"a", "b", "c", "none"} {
					ids[n] = s.RootModule().Resources["data.axm_mdm_devices."+n].Primary.Attributes["id"]
				}
				return nil
			},
		}},
	})
	if ids["a"] != ids["b"] {
		t.Errorf("same filters gave different ids: %q vs %q", ids["a"], ids["b"])
	}
	if ids["a"] == ids["c"] || ids["a"] == ids["none"] || ids["c"] == ids["none"] {
		t.Errorf("different filters shared an id: %v", ids)
	}
	if ids["none"] == "" || strings.ContainsAny(ids["none"], " :") {
		t.Errorf("id %q is not a hash", ids["none"])
	}
}

// TestMdmDevicesModelIsSentUnsplit checks a model identifier, which contains a comma, reaches Apple as one value.
func TestMdmDevicesModelIsSentUnsplit(t *testing.T) {
	s := fleet(t)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config:            filterConfig(`model = "Mac15,6"`),
			ConfigStateChecks: serialsCheck("MAC1"),
		}},
	})
	for _, r := range s.Requests() {
		if r.Path == "/v1/mdmDevices" && len(r.Query["filter[model]"]) > 0 {
			if got := r.Query["filter[model]"]; len(got) != 1 || got[0] != "Mac15,6" {
				t.Errorf("filter[model] = %q, want the single value Mac15,6", got)
			}
			return
		}
	}
	t.Error("no GET /v1/mdmDevices carried filter[model]")
}
