// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package fakeapple_test

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"github.com/neilmartin83/terraform-provider-axm/internal/client"
	"github.com/neilmartin83/terraform-provider-axm/internal/fakeapple"
)

func mdmFleet(t *testing.T) (*fakeapple.Server, *client.Client) {
	t.Helper()
	s := fakeapple.New(t)
	s.AddMdmDevice(fakeapple.MdmDevice{
		SerialNumber: "MAC1", DeviceName: "Work Mac", ProductFamily: "PRODUCT_FAMILY_MAC", Model: "Mac15,6", ModelName: "MacBook Pro", DeviceCapacity: "512GB",
		OsVersion: "15.1", OsVersionIsRelease: true, BuildVersion: "24B83", Platform: "PLATFORM_MACOS", EnrollmentType: "ORGO", UDID: "UDID-MAC1",
		IsSupervised: true, IsAppleSilicon: true, IsSystemIntegrityProtectionEnabled: true, IsFileVaultEnabled: true, IsFirewallEnabled: true,
		LastCheckInDateTime: "2025-06-01T00:00:00Z", LastEnrollment: "2025-01-01T00:00:00Z", DeviceCapacityInBytes: 512_000_000_000, AvailableDeviceCapacityInBytes: 200_000_000_000,
		InstalledApps: []fakeapple.MdmInstalledApp{{BundleID: "com.apple.Safari", AppName: "Safari", AppVersion: "18.1", InstallState: "INSTALLED"}},
	})
	s.AddMdmDevice(fakeapple.MdmDevice{
		SerialNumber: "PAD1", DeviceName: "Old iPad", ProductFamily: "PRODUCT_FAMILY_IPAD", Model: "iPad4,1", ModelName: "iPad Air", DeviceCapacity: "16GB",
		OsVersion: "9.3.5", Platform: "PLATFORM_IOS", EnrollmentType: "BYOD", UDID: "UDID-PAD1",
		LastCheckInDateTime: "2024-01-01T00:00:00Z", DeviceCapacityInBytes: 16_000_000_000, AvailableDeviceCapacityInBytes: 1_000_000_000,
		InstalledApps: []fakeapple.MdmInstalledApp{
			{BundleID: "com.slack", AppName: "Slack", AppVersion: "9.0", InstallState: "INSTALLED"},
			{BundleID: "com.apple.Safari", AppName: "Safari", AppVersion: "9.1", InstallState: "INSTALLED"},
		},
	})
	return s, newClient(t, s)
}

// getJSON GETs pathAndQuery with a valid token and decodes the body into out when out is not nil. With a nil out it expects a 400.
func getJSON(t *testing.T, s *fakeapple.Server, pathAndQuery string, out any) {
	t.Helper()
	status, body := rawGet(t, s, bearer(t, s), pathAndQuery)
	if out == nil {
		if status != http.StatusBadRequest {
			t.Errorf("GET %s = %d, want 400", pathAndQuery, status)
		}
		return
	}
	if status != http.StatusOK {
		t.Fatalf("GET %s = %d: %s", pathAndQuery, status, body)
	}
	if err := json.Unmarshal(body, out); err != nil {
		t.Fatal(err)
	}
}

func mdmSerials(t *testing.T, c *client.Client, params url.Values) []string {
	t.Helper()
	devices, err := c.GetMdmDevices(context.Background(), params)
	if err != nil {
		t.Fatalf("GetMdmDevices(%v): %v", params, err)
	}
	var serials []string
	for _, d := range devices {
		serials = append(serials, d.ID)
	}
	return serials
}

func TestFakeMdmDevicesFilters(t *testing.T) {
	_, c := mdmFleet(t)
	cases := []struct {
		name   string
		params url.Values
		want   []string
	}{
		{"none", nil, []string{"MAC1", "PAD1"}},
		{"serial", url.Values{"filter[serialNumber]": {"PAD1"}}, []string{"PAD1"}},
		{"values are not split on commas", url.Values{"filter[serialNumber]": {"PAD1,MAC1"}}, nil},
		{"platform", url.Values{"filter[platform]": {"PLATFORM_IOS"}}, []string{"PAD1"}},
		{"model with a comma", url.Values{"filter[model]": {"Mac15,6"}}, []string{"MAC1"}},
		{"model name", url.Values{"filter[modelName]": {"iPad Air"}}, []string{"PAD1"}},
		{"enrollment type is case sensitive", url.Values{"filter[enrollmentType]": {"orgo"}}, nil},
		{"enrollment type", url.Values{"filter[enrollmentType]": {"BYOD"}}, []string{"PAD1"}},
		{"flag true", url.Values{"filter[isSupervised]": {"true"}}, []string{"MAC1"}},
		{"flag false", url.Values{"filter[isSupervised]": {"false"}}, []string{"PAD1"}},
		{"os version release", url.Values{"filter[osVersionIsRelease]": {"true"}}, []string{"MAC1"}},
		{"os version exact", url.Values{"filter[osVersion]": {"9.3.5"}}, []string{"PAD1"}},
		{"os version compares as dotted numbers", url.Values{"filter[osVersion][GTE]": {"15.0"}}, []string{"MAC1"}},
		{"os version lt", url.Values{"filter[osVersion][LT]": {"10"}}, []string{"PAD1"}},
		{"last check in", url.Values{"filter[lastCheckIn][GT]": {"2025-01-01T00:00:00Z"}}, []string{"MAC1"}},
		{"last enrollment", url.Values{"filter[lastEnrollment][LTE]": {"2025-01-01T00:00:00Z"}}, []string{"MAC1"}},
		{"capacity bytes", url.Values{"filter[deviceCapacityInBytes][GTE]": {"100000000000"}}, []string{"MAC1"}},
		{"available bytes", url.Values{"filter[availableDeviceCapacityInBytes][LT]": {"2000000000"}}, []string{"PAD1"}},
		{"bundle id", url.Values{"filter[bundleId]": {"com.slack"}}, []string{"PAD1"}},
		{"app name", url.Values{"filter[appName]": {"Safari"}}, []string{"MAC1", "PAD1"}},
		{"app version range", url.Values{"filter[appVersion][GTE]": {"10"}}, []string{"MAC1"}},
		{"app filters match one app", url.Values{"filter[bundleId]": {"com.slack"}, "filter[appVersion]": {"9.1"}}, nil},
		{"filters combine", url.Values{"filter[appName]": {"Safari"}, "filter[platform]": {"PLATFORM_IOS"}}, []string{"PAD1"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := mdmSerials(t, c, tc.params); !slices.Equal(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestFakeMdmDevicesRejectsUnimplementedFilters(t *testing.T) {
	_, c := mdmFleet(t)
	for _, key := range []string{"filter[nope]", "filter[lastCheckIn]", "filter[osVersion][GREATER]", "filter[deviceCapacityInBytes]"} {
		_, err := c.GetMdmDevices(context.Background(), url.Values{key: {"1"}})
		if apiError(t, err).StatusCode != http.StatusBadRequest {
			t.Errorf("%s: want 400, got %v", key, err)
		}
	}
	for _, params := range []url.Values{{"filter[lastCheckIn][GT]": {"yesterday"}}, {"filter[deviceCapacityInBytes][GT]": {"big"}}, {"filter[isSupervised]": {"maybe"}}} {
		_, err := c.GetMdmDevices(context.Background(), params)
		if apiError(t, err).StatusCode != http.StatusBadRequest {
			t.Errorf("%v: want 400, got %v", params, err)
		}
	}
}

func TestFakeMdmDevicesSummaryFields(t *testing.T) {
	s, c := mdmFleet(t)
	devices, err := c.GetMdmDevices(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	a := devices[0].Attributes
	if a.Model != "Mac15,6" || a.DeviceCapacity != "512GB" || a.SerialNumber != "MAC1" || a.DeviceName != "Work Mac" || a.ProductFamily != "PRODUCT_FAMILY_MAC" {
		t.Errorf("summary attributes = %+v", a)
	}
	if a.InstalledAppCount == nil || *a.InstalledAppCount != 1 || *devices[1].Attributes.InstalledAppCount != 2 {
		t.Errorf("installedAppCount = %v / %v, want 1 and 2", a.InstalledAppCount, devices[1].Attributes.InstalledAppCount)
	}

	// Without a fields[mdmDevices] naming installedAppCount, Apple leaves it out.
	var raw struct {
		Data []struct {
			Attributes map[string]any `json:"attributes"`
		} `json:"data"`
	}
	getJSON(t, s, "/v1/mdmDevices", &raw)
	if _, present := raw.Data[0].Attributes["installedAppCount"]; present {
		t.Error("installedAppCount returned without being requested")
	}
	if _, present := raw.Data[0].Attributes["model"]; !present {
		t.Error("model missing from the default summary")
	}
	var narrow struct {
		Data []struct {
			Attributes map[string]any `json:"attributes"`
		} `json:"data"`
	}
	getJSON(t, s, "/v1/mdmDevices?fields[mdmDevices]=serialNumber", &narrow)
	if len(narrow.Data[0].Attributes) != 1 {
		t.Errorf("fields[mdmDevices]=serialNumber returned %v", narrow.Data[0].Attributes)
	}
	getJSON(t, s, "/v1/mdmDevices?fields[mdmDevices]=bogus", nil)
}

func TestFakeMdmDeviceDetail(t *testing.T) {
	s, c := mdmFleet(t)
	d, err := c.GetMdmDeviceDetail(context.Background(), "MAC1", nil)
	if err != nil {
		t.Fatal(err)
	}
	a := d.Attributes
	if d.Type != "mdmDeviceDetails" || d.ID != "MAC1" || a.UDID != "UDID-MAC1" || a.BuildVersion != "24B83" || a.LastEnrollment != "2025-01-01T00:00:00.000Z" {
		t.Errorf("detail = %+v", d)
	}
	if a.IsSupervised == nil || !*a.IsSupervised || a.IsMultiUser == nil || *a.IsMultiUser {
		t.Errorf("isSupervised/isMultiUser = %v/%v", a.IsSupervised, a.IsMultiUser)
	}
	if a.DeviceCapacityInBytes == nil || *a.DeviceCapacityInBytes != 512_000_000_000 {
		t.Errorf("deviceCapacityInBytes = %v", a.DeviceCapacityInBytes)
	}
	if len(a.InstalledApps) != 1 || a.InstalledApps[0].BundleID != "com.apple.Safari" {
		t.Errorf("installedApps = %+v", a.InstalledApps)
	}

	// Without fields[mdmDeviceDetails] naming installedApps, Apple leaves them out.
	var raw struct {
		Data struct {
			Attributes map[string]any `json:"attributes"`
		} `json:"data"`
	}
	getJSON(t, s, "/v1/mdmDevices/MAC1/details", &raw)
	if _, present := raw.Data.Attributes["installedApps"]; present {
		t.Error("installedApps returned without being requested")
	}
	var narrow struct {
		Data struct {
			Attributes map[string]any `json:"attributes"`
		} `json:"data"`
	}
	getJSON(t, s, "/v1/mdmDevices/MAC1/details?fields[mdmDeviceDetails]=udid", &narrow)
	if len(narrow.Data.Attributes) != 1 {
		t.Errorf("fields[mdmDeviceDetails]=udid returned %v", narrow.Data.Attributes)
	}

	_, err = c.GetMdmDeviceDetail(context.Background(), "NOPE", nil)
	if apiError(t, err).StatusCode != http.StatusNotFound {
		t.Errorf("unknown device: %v", err)
	}
}
