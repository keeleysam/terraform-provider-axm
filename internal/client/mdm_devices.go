// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// MdmDeviceResponse represents a response that contains a list of Apple devices
// enrolled in a device management service.
type MdmDeviceResponse struct {
	Data  []MdmDevice        `json:"data"`
	Links PagedDocumentLinks `json:"links"`
	Meta  Meta               `json:"meta"`
}

// MdmDevice represents a device management service enrolled device resource.
type MdmDevice struct {
	Type       string             `json:"type"`
	ID         string             `json:"id"`
	Attributes MdmDeviceAttribute `json:"attributes"`
	Links      ResourceLinks      `json:"links"`
}

// MdmDeviceAttribute represents attributes that describe a device management
// service enrolled device resource.
type MdmDeviceAttribute struct {
	DeviceCapacity string `json:"deviceCapacity,omitempty"`
	DeviceName     string `json:"deviceName,omitempty"`
	EnrolledUserID string `json:"enrolledUserId,omitempty"`
	// InstalledAppCount is only in the response when fields[mdmDevices] asks for installedAppCount, which GetMdmDevices does.
	InstalledAppCount *int64 `json:"installedAppCount,omitzero"`
	Model             string `json:"model,omitempty"`
	ProductFamily     string `json:"productFamily,omitempty"`
	SerialNumber      string `json:"serialNumber,omitempty"`
}

// MdmDeviceDetailResponse represents a response that contains the detailed
// information for an Apple device enrolled in a device management service.
type MdmDeviceDetailResponse struct {
	Data  MdmDeviceDetail `json:"data"`
	Links DocumentLinks   `json:"links"`
}

// MdmDeviceDetail represents the detailed information for a device management
// service enrolled device resource.
type MdmDeviceDetail struct {
	Type       string                   `json:"type"`
	ID         string                   `json:"id"`
	Attributes MdmDeviceDetailAttribute `json:"attributes"`
	Links      ResourceLinks            `json:"links"`
}

// MdmDeviceDetailAttribute represents detailed attributes that describe a device
// management service enrolled device resource.
type MdmDeviceDetailAttribute struct {
	AvailableDeviceCapacityInBytes     *int64         `json:"availableDeviceCapacityInBytes,omitzero"`
	BluetoothMacAddress                string         `json:"bluetoothMacAddress,omitempty"`
	BuildVersion                       string         `json:"buildVersion,omitempty"`
	DeviceCapacityInBytes              *int64         `json:"deviceCapacityInBytes,omitzero"`
	DeviceEraseStatus                  string         `json:"deviceEraseStatus,omitempty"`
	DeviceLockStatus                   string         `json:"deviceLockStatus,omitempty"`
	DeviceModel                        string         `json:"deviceModel,omitempty"`
	DeviceName                         string         `json:"deviceName,omitempty"`
	EthernetMacAddress                 string         `json:"ethernetMacAddress,omitempty"`
	IMEI                               []string       `json:"imei,omitempty"`
	InstalledApps                      []InstalledApp `json:"installedApps,omitempty"`
	IsAppleSilicon                     *bool          `json:"isAppleSilicon,omitzero"`
	IsDeclarativeManagementEnabled     *bool          `json:"isDeclarativeManagementEnabled,omitzero"`
	IsFileVaultEnabled                 *bool          `json:"isFileVaultEnabled,omitzero"`
	IsFirewallEnabled                  *bool          `json:"isFirewallEnabled,omitzero"`
	IsMultiUser                        *bool          `json:"isMultiUser,omitzero"`
	IsSupervised                       *bool          `json:"isSupervised,omitzero"`
	IsSystemIntegrityProtectionEnabled *bool          `json:"isSystemIntegrityProtectionEnabled,omitzero"`
	IsUserApprovedMdm                  *bool          `json:"isUserApprovedMdm,omitzero"`
	LastCheckInDateTime                string         `json:"lastCheckInDateTime,omitempty"`
	LastEnrollment                     string         `json:"lastEnrollment,omitempty"`
	LostModeStatus                     string         `json:"lostModeStatus,omitempty"`
	MEID                               []string       `json:"meid,omitempty"`
	OsVersion                          string         `json:"osVersion,omitempty"`
	Platform                           string         `json:"platform,omitempty"`
	SerialNumber                       string         `json:"serialNumber,omitempty"`
	// StorageFreeCapacity and StorageTotalCapacity are in gigabytes and deprecated in favor of the capacities in bytes.
	StorageFreeCapacity  *int64 `json:"storageFreeCapacity,omitzero"`
	StorageTotalCapacity *int64 `json:"storageTotalCapacity,omitzero"`
	UDID                 string `json:"udid,omitempty"`
	WifiMacAddress       string `json:"wifiMacAddress,omitempty"`
}

// InstalledApp is an app installed on a device. Apple returns at most 100 per device, and only when fields[mdmDeviceDetails] asks for installedApps, which GetMdmDeviceDetail does.
type InstalledApp struct {
	BundleID string `json:"bundleId,omitempty"`
	// AppName is null for custom and in-house apps.
	AppName         string `json:"appName,omitempty"`
	AppVersion      string `json:"appVersion,omitempty"`
	InstallState    string `json:"installState,omitempty"`
	UpdateAvailable *bool  `json:"updateAvailable,omitzero"`
}

// mdmDeviceListFields are the attributes GetMdmDevices asks for with fields[mdmDevices]: every documented attribute. Apple leaves installedAppCount out unless it is named, so the list has to be explicit. "details" is the relationship, not an attribute.
var mdmDeviceListFields = []string{"serialNumber", "deviceName", "productFamily", "enrolledUserId", "model", "deviceCapacity", "installedAppCount"}

// mdmDeviceDetailFields are the attributes GetMdmDeviceDetail asks for with fields[mdmDeviceDetails]: every documented attribute. Apple leaves installedApps out unless it is named.
var mdmDeviceDetailFields = []string{
	"serialNumber", "deviceName", "deviceModel", "osVersion", "platform", "imei", "meid", "wifiMacAddress", "bluetoothMacAddress", "ethernetMacAddress",
	"lastCheckInDateTime", "isFirewallEnabled", "isFileVaultEnabled", "storageFreeCapacity", "storageTotalCapacity", "deviceLockStatus", "deviceEraseStatus", "lostModeStatus",
	"udid", "buildVersion", "isSupervised", "isAppleSilicon", "isMultiUser", "isSystemIntegrityProtectionEnabled", "isUserApprovedMdm", "isDeclarativeManagementEnabled",
	"lastEnrollment", "deviceCapacityInBytes", "availableDeviceCapacityInBytes", "installedApps",
}

/*
MdmDeviceFilter holds the filters GET /v1/mdmDevices accepts (Apple Business API 2.9), keyed by the name inside filter[...]. Empty entries are not sent.

Values are the filters that take several values: QueryParams sorts them and joins them with commas into the one filter parameter. Flags are the Boolean filters, sent as true or false. Ranges are the filters with Apple's GT, GTE, LT and LTE operators, sent as filter[name][OP].
*/
type MdmDeviceFilter struct {
	Values map[string][]string
	Flags  map[string]bool
	Ranges map[string]Range
}

// QueryParams renders the filter as the filter[...] query parameters Apple documents.
func (f MdmDeviceFilter) QueryParams() url.Values {
	params := url.Values{}
	for name, values := range f.Values {
		if len(values) > 0 {
			params.Set("filter["+name+"]", strings.Join(slices.Sorted(slices.Values(values)), ","))
		}
	}
	for name, on := range f.Flags {
		params.Set("filter["+name+"]", strconv.FormatBool(on))
	}
	for name, r := range f.Ranges {
		for op, bound := range map[string]string{"GT": r.GT, "GTE": r.GTE, "LT": r.LT, "LTE": r.LTE} {
			if bound != "" {
				params.Set("filter["+name+"]["+op+"]", bound)
			}
		}
	}
	return params
}

// GetMdmDevices retrieves all Apple devices enrolled in a device management
// service, following pagination. queryParams carries filters such as those from MdmDeviceFilter.QueryParams. Unless it sets fields[mdmDevices], every documented attribute is requested.
func (c *Client) GetMdmDevices(ctx context.Context, queryParams url.Values) ([]MdmDevice, error) {
	var allDevices []MdmDevice
	nextCursor := ""
	limit := 1000

	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet,
			fmt.Sprintf("%s/v1/mdmDevices", c.baseURL), nil)
		if err != nil {
			return nil, err
		}
		params := make(url.Values)
		maps.Copy(params, queryParams)
		if !params.Has("fields[mdmDevices]") {
			params.Set("fields[mdmDevices]", strings.Join(mdmDeviceListFields, ","))
		}
		params.Set("limit", strconv.Itoa(limit))
		if nextCursor != "" {
			params.Set("cursor", nextCursor)
		}
		req.URL.RawQuery = params.Encode()

		req.Header.Set("Accept", "application/json")

		resp, err := c.doRequest(ctx, req)
		if err != nil {
			return nil, err
		}

		if err := func() error {
			defer func() { _ = resp.Body.Close() }()

			if resp.StatusCode != http.StatusOK {
				return c.handleErrorResponse(resp)
			}

			var response MdmDeviceResponse
			if err := json.UnmarshalRead(resp.Body, &response); err != nil {
				return fmt.Errorf("failed to decode response JSON: %w", err)
			}

			allDevices = append(allDevices, response.Data...)
			nextCursor = response.Meta.Paging.NextCursor
			return nil
		}(); err != nil {
			return nil, err
		}

		if nextCursor == "" {
			break
		}
	}

	return allDevices, nil
}

// GetMdmDeviceDetail retrieves detailed information about a specific Apple
// device enrolled in a device management service. Unless queryParams sets fields[mdmDeviceDetails], every documented attribute is requested.
func (c *Client) GetMdmDeviceDetail(ctx context.Context, id string, queryParams url.Values) (*MdmDeviceDetail, error) {
	params := make(url.Values)
	maps.Copy(params, queryParams)
	if !params.Has("fields[mdmDeviceDetails]") {
		params.Set("fields[mdmDeviceDetails]", strings.Join(mdmDeviceDetailFields, ","))
	}
	baseURL := fmt.Sprintf("%s/v1/mdmDevices/%s/details?%s", c.baseURL, url.PathEscape(id), params.Encode())

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Accept", "application/json")

	resp, err := c.doRequest(ctx, req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, c.handleErrorResponse(resp)
	}

	var response MdmDeviceDetailResponse
	if err := json.UnmarshalRead(resp.Body, &response); err != nil {
		return nil, fmt.Errorf("failed to decode response JSON: %w", err)
	}

	return &response.Data, nil
}
