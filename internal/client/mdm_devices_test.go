// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

func TestGetMdmDevices_SinglePage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("expected GET, got %s", r.Method)
		}
		if r.URL.Path != "/v1/mdmDevices" {
			t.Errorf("expected path /v1/mdmDevices, got %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		resp := MdmDeviceResponse{
			Data: []MdmDevice{
				{Type: "mdmDevices", ID: "dev-1", Attributes: MdmDeviceAttribute{SerialNumber: "SN001", DeviceName: "Neil's MacBook Pro", ProductFamily: "Mac"}},
				{Type: "mdmDevices", ID: "dev-2", Attributes: MdmDeviceAttribute{SerialNumber: "SN002", DeviceName: "Classroom iPad", ProductFamily: "iPad"}},
			},
			Meta: Meta{Paging: Paging{Limit: 100}},
		}
		_, _ = w.Write(mustMarshalJSON(t, resp))
	}))
	defer server.Close()

	c := newTestClient(t, server)
	devices, err := c.GetMdmDevices(context.Background(), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(devices) != 2 {
		t.Fatalf("expected 2 devices, got %d", len(devices))
	}
	if devices[0].Attributes.SerialNumber != "SN001" {
		t.Errorf("expected serial SN001, got %s", devices[0].Attributes.SerialNumber)
	}
	if devices[0].Attributes.DeviceName != "Neil's MacBook Pro" {
		t.Errorf("expected deviceName 'Neil\\'s MacBook Pro', got %s", devices[0].Attributes.DeviceName)
	}
	if devices[1].ID != "dev-2" {
		t.Errorf("expected ID dev-2, got %s", devices[1].ID)
	}
}

func TestGetMdmDevices_MultiPage(t *testing.T) {
	var requestCount atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count := requestCount.Add(1)
		q := r.URL.Query()

		if q.Get("limit") != "1000" {
			t.Errorf("expected limit=1000, got %s", q.Get("limit"))
		}

		w.Header().Set("Content-Type", "application/json")
		if count == 1 {
			resp := MdmDeviceResponse{
				Data: []MdmDevice{
					{Type: "mdmDevices", ID: "dev-1", Attributes: MdmDeviceAttribute{SerialNumber: "SN001", DeviceName: "Work Mac", ProductFamily: "Mac"}},
					{Type: "mdmDevices", ID: "dev-2", Attributes: MdmDeviceAttribute{SerialNumber: "SN002", DeviceName: "Lab iPad", ProductFamily: "iPad"}},
				},
				Meta: Meta{Paging: Paging{Limit: 1000, NextCursor: "next-page"}},
			}
			_, _ = w.Write(mustMarshalJSON(t, resp))
			return
		}
		if q.Get("cursor") != "next-page" {
			t.Errorf("expected cursor=next-page, got %s", q.Get("cursor"))
		}
		resp := MdmDeviceResponse{
			Data: []MdmDevice{
				{Type: "mdmDevices", ID: "dev-3", Attributes: MdmDeviceAttribute{SerialNumber: "SN003", DeviceName: "Dev iPhone", ProductFamily: "iPhone"}},
			},
			Meta: Meta{Paging: Paging{Limit: 100}},
		}
		_, _ = w.Write(mustMarshalJSON(t, resp))
	}))
	defer server.Close()

	c := newTestClient(t, server)
	devices, err := c.GetMdmDevices(context.Background(), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(devices) != 3 {
		t.Fatalf("expected 3 devices, got %d", len(devices))
	}
	if got := requestCount.Load(); got != 2 {
		t.Fatalf("expected 2 requests, got %d", got)
	}
}

func TestGetMdmDevices_Empty(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		resp := MdmDeviceResponse{
			Data: []MdmDevice{},
			Meta: Meta{Paging: Paging{Limit: 100}},
		}
		_, _ = w.Write(mustMarshalJSON(t, resp))
	}))
	defer server.Close()

	c := newTestClient(t, server)
	devices, err := c.GetMdmDevices(context.Background(), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(devices) != 0 {
		t.Fatalf("expected 0 devices, got %d", len(devices))
	}
}

func TestGetMdmDevices_Error(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"errors":[{"id":"e1","status":"500","code":"INTERNAL","title":"Server Error","detail":"Internal failure"}]}`))
	}))
	defer server.Close()

	c := newTestClient(t, server)
	_, err := c.GetMdmDevices(context.Background(), nil)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "Server Error") {
		t.Errorf("expected 'Server Error' in error, got %q", err.Error())
	}
}

func TestGetMdmDeviceDetail_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("expected GET, got %s", r.Method)
		}
		if r.URL.Path != "/v1/mdmDevices/dev-1/details" {
			t.Errorf("expected path /v1/mdmDevices/dev-1/details, got %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		detailAttrs := MdmDeviceDetailAttribute{
			SerialNumber:        "SN001",
			DeviceModel:         "MacBook Pro",
			DeviceName:          "Neil's MacBook Pro",
			OsVersion:           "15.4",
			Platform:            "mac",
			WifiMacAddress:      "00:11:22:33:44:55",
			BluetoothMacAddress: "66:77:88:99:AA:BB",
			IsFirewallEnabled:   new(true),
		}
		resp := MdmDeviceDetailResponse{
			Data: MdmDeviceDetail{
				Type:       "mdmDeviceDetails",
				ID:         "dev-1",
				Attributes: detailAttrs,
			},
			Links: DocumentLinks{Self: "http://example.com/v1/mdmDevices/dev-1/details"},
		}
		_, _ = w.Write(mustMarshalJSON(t, resp))
	}))
	defer server.Close()

	c := newTestClient(t, server)
	detail, err := c.GetMdmDeviceDetail(context.Background(), "dev-1", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if detail.ID != "dev-1" {
		t.Errorf("expected ID dev-1, got %s", detail.ID)
	}
	if detail.Attributes.SerialNumber != "SN001" {
		t.Errorf("expected serial SN001, got %s", detail.Attributes.SerialNumber)
	}
	if detail.Attributes.DeviceModel != "MacBook Pro" {
		t.Errorf("expected deviceModel 'MacBook Pro', got %s", detail.Attributes.DeviceModel)
	}
	if detail.Attributes.WifiMacAddress != "00:11:22:33:44:55" {
		t.Errorf("expected wifiMacAddress 00:11:22:33:44:55, got %s", detail.Attributes.WifiMacAddress)
	}
	if *detail.Attributes.IsFirewallEnabled != true {
		t.Errorf("expected isFirewallEnabled true, got %v", *detail.Attributes.IsFirewallEnabled)
	}
}

func TestGetMdmDeviceDetail_NotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"errors":[{"id":"e1","status":"404","code":"NOT_FOUND","title":"Not Found","detail":"Resource not found"}]}`))
	}))
	defer server.Close()

	c := newTestClient(t, server)
	_, err := c.GetMdmDeviceDetail(context.Background(), "missing", nil)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !strings.Contains(err.Error(), "Not Found") {
		t.Errorf("expected 'Not Found' in error, got %q", err.Error())
	}
}

func TestMdmDeviceFilterQueryParams(t *testing.T) {
	f := MdmDeviceFilter{
		Values: map[string][]string{
			"serialNumber":  {"SN2", "SN1"},
			"productFamily": {"PRODUCT_FAMILY_MAC"},
			"empty":         nil,
		},
		Flags: map[string]bool{"isSupervised": true, "isFirewallEnabled": false},
		Ranges: map[string]Range{
			"osVersion":             {GTE: "15.0", LT: "16"},
			"lastCheckIn":           {GT: "2025-01-01T00:00:00Z"},
			"deviceCapacityInBytes": {LTE: "512000000000"},
			"unset":                 {},
		},
	}
	want := url.Values{
		"filter[serialNumber]":               {"SN1,SN2"},
		"filter[productFamily]":              {"PRODUCT_FAMILY_MAC"},
		"filter[isSupervised]":               {"true"},
		"filter[isFirewallEnabled]":          {"false"},
		"filter[osVersion][GTE]":             {"15.0"},
		"filter[osVersion][LT]":              {"16"},
		"filter[lastCheckIn][GT]":            {"2025-01-01T00:00:00Z"},
		"filter[deviceCapacityInBytes][LTE]": {"512000000000"},
	}
	got := f.QueryParams()
	if len(got) != len(want) {
		t.Errorf("got %d parameters %v, want %d %v", len(got), got, len(want), want)
	}
	for k, v := range want {
		if got.Get(k) != v[0] {
			t.Errorf("%s = %q, want %q", k, got.Get(k), v[0])
		}
	}
	if len((MdmDeviceFilter{}).QueryParams()) != 0 {
		t.Error("an empty filter must send no parameters")
	}
}

func TestGetMdmDevices_RequestsSummaryFieldsAndFilters(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if got, want := q.Get("fields[mdmDevices]"), "serialNumber,deviceName,productFamily,enrolledUserId,model,deviceCapacity,installedAppCount"; got != want {
			t.Errorf("fields[mdmDevices] = %q, want %q", got, want)
		}
		if got := q.Get("filter[platform]"); got != "PLATFORM_MACOS" {
			t.Errorf("filter[platform] = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"type":"mdmDevices","id":"SN1","attributes":{"serialNumber":"SN1","model":"Mac15,6","deviceCapacity":"512GB","installedAppCount":0}}],"meta":{"paging":{"limit":1000}}}`))
	}))
	defer server.Close()

	c := newTestClient(t, server)
	devices, err := c.GetMdmDevices(context.Background(), url.Values{"filter[platform]": {"PLATFORM_MACOS"}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	a := devices[0].Attributes
	if a.Model != "Mac15,6" || a.DeviceCapacity != "512GB" {
		t.Errorf("model/deviceCapacity = %q/%q", a.Model, a.DeviceCapacity)
	}
	if a.InstalledAppCount == nil || *a.InstalledAppCount != 0 {
		t.Errorf("installedAppCount = %v, want a pointer to 0", a.InstalledAppCount)
	}
}

func TestGetMdmDeviceDetail_DecodesAPI29Fields(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		want := "serialNumber,deviceName,deviceModel,osVersion,platform,imei,meid,wifiMacAddress,bluetoothMacAddress,ethernetMacAddress,lastCheckInDateTime,isFirewallEnabled,isFileVaultEnabled,storageFreeCapacity,storageTotalCapacity,deviceLockStatus,deviceEraseStatus,lostModeStatus,udid,buildVersion,isSupervised,isAppleSilicon,isMultiUser,isSystemIntegrityProtectionEnabled,isUserApprovedMdm,isDeclarativeManagementEnabled,lastEnrollment,deviceCapacityInBytes,availableDeviceCapacityInBytes,installedApps"
		if got := r.URL.Query().Get("fields[mdmDeviceDetails]"); got != want {
			t.Errorf("fields[mdmDeviceDetails] = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"type":"mdmDeviceDetails","id":"SN1","attributes":{
			"udid":"00008112-001A","buildVersion":"24B83","isSupervised":true,"isAppleSilicon":true,"isMultiUser":false,
			"isSystemIntegrityProtectionEnabled":true,"isUserApprovedMdm":true,"isDeclarativeManagementEnabled":false,
			"lastEnrollment":"2025-01-02T03:04:05Z","deviceCapacityInBytes":512000000000,"availableDeviceCapacityInBytes":200000000000,
			"installedApps":[{"bundleId":"com.apple.Safari","appName":"Safari","appVersion":"18.1","installState":"INSTALLED","updateAvailable":false},{"bundleId":"com.example.inhouse","appName":null,"appVersion":"1.0","installState":"INSTALLED","updateAvailable":true}]}},"links":{"self":"x"}}`))
	}))
	defer server.Close()

	c := newTestClient(t, server)
	d, err := c.GetMdmDeviceDetail(context.Background(), "SN1", nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	a := d.Attributes
	if a.UDID != "00008112-001A" || a.BuildVersion != "24B83" || a.LastEnrollment != "2025-01-02T03:04:05Z" {
		t.Errorf("udid/buildVersion/lastEnrollment = %q/%q/%q", a.UDID, a.BuildVersion, a.LastEnrollment)
	}
	for name, p := range map[string]*bool{"isSupervised": a.IsSupervised, "isAppleSilicon": a.IsAppleSilicon, "isSystemIntegrityProtectionEnabled": a.IsSystemIntegrityProtectionEnabled, "isUserApprovedMdm": a.IsUserApprovedMdm} {
		if p == nil || !*p {
			t.Errorf("%s = %v, want true", name, p)
		}
	}
	for name, p := range map[string]*bool{"isMultiUser": a.IsMultiUser, "isDeclarativeManagementEnabled": a.IsDeclarativeManagementEnabled} {
		if p == nil || *p {
			t.Errorf("%s = %v, want a pointer to false", name, p)
		}
	}
	if a.DeviceCapacityInBytes == nil || *a.DeviceCapacityInBytes != 512000000000 || a.AvailableDeviceCapacityInBytes == nil || *a.AvailableDeviceCapacityInBytes != 200000000000 {
		t.Errorf("capacities = %v/%v", a.DeviceCapacityInBytes, a.AvailableDeviceCapacityInBytes)
	}
	if len(a.InstalledApps) != 2 || a.InstalledApps[0].BundleID != "com.apple.Safari" || a.InstalledApps[0].AppName != "Safari" || a.InstalledApps[0].InstallState != "INSTALLED" {
		t.Fatalf("installedApps = %+v", a.InstalledApps)
	}
	if a.InstalledApps[1].AppName != "" || a.InstalledApps[1].UpdateAvailable == nil || !*a.InstalledApps[1].UpdateAvailable {
		t.Errorf("custom app = %+v, want a null name and an update available", a.InstalledApps[1])
	}
}
