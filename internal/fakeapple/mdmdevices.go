// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package fakeapple

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

/*
MdmDevice is a device enrolled in Apple's built-in device management, as GET /v1/mdmDevices and GET /v1/mdmDevices/{id}/details report it (Apple Business API 2.9). The device ID is its serial number.

ModelName (the marketing name) and EnrollmentType (ORGO, UAORGO or BYOD) are only filter targets: Apple documents filter[modelName] and filter[enrollmentType] but returns neither as an attribute. Dates are RFC 3339.
*/
type MdmDevice struct {
	SerialNumber   string
	DeviceName     string
	EnrolledUserID string
	ProductFamily  string
	Model          string
	ModelName      string
	DeviceCapacity string

	OsVersion          string
	OsVersionIsRelease bool
	BuildVersion       string
	Platform           string
	EnrollmentType     string
	UDID               string

	IsSupervised                       bool
	IsAppleSilicon                     bool
	IsMultiUser                        bool
	IsSystemIntegrityProtectionEnabled bool
	IsFirewallEnabled                  bool
	IsFileVaultEnabled                 bool
	IsUserApprovedMdm                  bool
	IsDeclarativeManagementEnabled     bool

	LastCheckInDateTime string
	LastEnrollment      string

	DeviceCapacityInBytes          int64
	AvailableDeviceCapacityInBytes int64

	DeviceLockStatus  string
	DeviceEraseStatus string
	LostModeStatus    string

	IMEI                []string
	MEID                []string
	WifiMacAddress      string
	BluetoothMacAddress string
	EthernetMacAddress  string

	InstalledApps []MdmInstalledApp
}

// MdmInstalledApp is an app installed on an MdmDevice.
type MdmInstalledApp struct {
	BundleID        string
	AppName         string
	AppVersion      string
	InstallState    string
	UpdateAvailable bool
}

func (s *Server) mdmDeviceRoutes() []route {
	return []route{
		{pattern: "GET /v1/mdmDevices", handler: s.listMdmDevices},
		{pattern: "GET /v1/mdmDevices/{id}/details", handler: s.getMdmDeviceDetails},
	}
}

// AddMdmDevice adds a device enrolled in Apple's built-in device management, identified by its serial number.
func (s *Server) AddMdmDevice(d MdmDevice) {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if d.SerialNumber == "" {
		s.t.Fatal("fakeapple: an MDM device needs a serial number")
	}
	if _, ok := s.mdmDevices[d.SerialNumber]; ok {
		s.t.Fatalf("fakeapple: MDM device %q already exists", d.SerialNumber)
	}
	d.LastCheckInDateTime = appleDateTime(d.LastCheckInDateTime)
	d.LastEnrollment = appleDateTime(d.LastEnrollment)
	s.mdmDevices[d.SerialNumber] = &d
	s.mdmDeviceOrder = append(s.mdmDeviceOrder, d.SerialNumber)
}

// mdmDeviceListFields and mdmDeviceDetailFields are the attributes Apple documents for fields[mdmDevices] and fields[mdmDeviceDetails]. Without the parameter the response leaves out installedAppCount and installedApps.
var (
	mdmDeviceListFields   = []string{"serialNumber", "deviceName", "productFamily", "enrolledUserId", "model", "deviceCapacity", "installedAppCount"}
	mdmDeviceDetailFields = []string{
		"serialNumber", "deviceName", "deviceModel", "osVersion", "platform", "imei", "meid", "wifiMacAddress", "bluetoothMacAddress", "ethernetMacAddress",
		"lastCheckInDateTime", "isFirewallEnabled", "isFileVaultEnabled", "storageFreeCapacity", "storageTotalCapacity", "deviceLockStatus", "deviceEraseStatus", "lostModeStatus",
		"udid", "buildVersion", "isSupervised", "isAppleSilicon", "isMultiUser", "isSystemIntegrityProtectionEnabled", "isUserApprovedMdm", "isDeclarativeManagementEnabled",
		"lastEnrollment", "deviceCapacityInBytes", "availableDeviceCapacityInBytes", "installedApps",
	}
)

// selectFields keeps the attributes a fields[...] parameter names. With no parameter it keeps everything except the opt-in attributes. It writes a 400 and returns ok=false for a name Apple does not document.
func (s *Server) selectFields(w http.ResponseWriter, r *http.Request, param string, documented []string, optIn string, attrs map[string]any) (map[string]any, bool) {
	raw := r.URL.Query().Get(param)
	if raw == "" {
		out := map[string]any{}
		for k, v := range attrs {
			if k != optIn {
				out[k] = v
			}
		}
		return out, true
	}
	out := map[string]any{}
	for _, name := range strings.Split(raw, ",") {
		if name == "details" && param == "fields[mdmDevices]" {
			continue
		}
		if !slices.Contains(documented, name) {
			s.parameterError(w, fmt.Sprintf("'%s' is not a documented value for %s", name, param))
			return nil, false
		}
		out[name] = attrs[name]
	}
	return out, true
}

func (s *Server) mdmDeviceSummary(r *http.Request, w http.ResponseWriter, d *MdmDevice) (map[string]any, bool) {
	attrs := map[string]any{
		"serialNumber":      d.SerialNumber,
		"deviceName":        d.DeviceName,
		"productFamily":     d.ProductFamily,
		"enrolledUserId":    d.EnrolledUserID,
		"model":             d.Model,
		"deviceCapacity":    d.DeviceCapacity,
		"installedAppCount": len(d.InstalledApps),
	}
	selected, ok := s.selectFields(w, r, "fields[mdmDevices]", mdmDeviceListFields, "installedAppCount", attrs)
	if !ok {
		return nil, false
	}
	return map[string]any{"type": "mdmDevices", "id": d.SerialNumber, "attributes": selected, "links": map[string]any{"self": s.URL + "/v1/mdmDevices/" + d.SerialNumber}}, true
}

func (d *MdmDevice) detailAttributes() map[string]any {
	apps := []any{}
	for _, a := range d.InstalledApps {
		apps = append(apps, map[string]any{
			"bundleId": a.BundleID, "appName": nullable(a.AppName), "appVersion": a.AppVersion, "installState": a.InstallState, "updateAvailable": a.UpdateAvailable,
		})
	}
	deviceModel := d.ModelName
	if deviceModel == "" {
		deviceModel = d.Model
	}
	return map[string]any{
		"serialNumber": d.SerialNumber, "deviceName": d.DeviceName, "deviceModel": deviceModel, "osVersion": d.OsVersion, "platform": d.Platform,
		"imei": nonNil(d.IMEI), "meid": nonNil(d.MEID),
		"wifiMacAddress": d.WifiMacAddress, "bluetoothMacAddress": d.BluetoothMacAddress, "ethernetMacAddress": d.EthernetMacAddress,
		"lastCheckInDateTime": d.LastCheckInDateTime, "isFirewallEnabled": d.IsFirewallEnabled, "isFileVaultEnabled": d.IsFileVaultEnabled,
		"storageFreeCapacity": d.AvailableDeviceCapacityInBytes / 1_000_000_000, "storageTotalCapacity": d.DeviceCapacityInBytes / 1_000_000_000,
		"deviceLockStatus": d.DeviceLockStatus, "deviceEraseStatus": d.DeviceEraseStatus, "lostModeStatus": d.LostModeStatus,
		"udid": d.UDID, "buildVersion": d.BuildVersion, "isSupervised": d.IsSupervised, "isAppleSilicon": d.IsAppleSilicon, "isMultiUser": d.IsMultiUser,
		"isSystemIntegrityProtectionEnabled": d.IsSystemIntegrityProtectionEnabled, "isUserApprovedMdm": d.IsUserApprovedMdm,
		"isDeclarativeManagementEnabled": d.IsDeclarativeManagementEnabled, "lastEnrollment": d.LastEnrollment,
		"deviceCapacityInBytes": d.DeviceCapacityInBytes, "availableDeviceCapacityInBytes": d.AvailableDeviceCapacityInBytes,
		"installedApps": apps,
	}
}

func nonNil(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

func (s *Server) getMdmDeviceDetails(w http.ResponseWriter, r *http.Request) {
	d, ok := s.mdmDevices[r.PathValue("id")]
	if !ok {
		s.notFound(w, "mdmDevices", r.PathValue("id"))
		return
	}
	attrs, ok := s.selectFields(w, r, "fields[mdmDeviceDetails]", mdmDeviceDetailFields, "installedApps", d.detailAttributes())
	if !ok {
		return
	}
	self := s.URL + r.URL.Path
	writeJSON(w, http.StatusOK, map[string]any{
		"data":  map[string]any{"type": "mdmDeviceDetails", "id": d.SerialNumber, "attributes": attrs, "links": map[string]any{"self": self}},
		"links": map[string]any{"self": self},
	})
}

func (s *Server) listMdmDevices(w http.ResponseWriter, r *http.Request) {
	match, ok := s.mdmDeviceMatcher(w, r)
	if !ok {
		return
	}
	var devices []*MdmDevice
	for _, serial := range s.mdmDeviceOrder {
		if d := s.mdmDevices[serial]; match(d) {
			devices = append(devices, d)
		}
	}
	start, end, meta, links, ok := s.paginate(w, r, len(devices))
	if !ok {
		return
	}
	data := []any{}
	for _, d := range devices[start:end] {
		resource, ok := s.mdmDeviceSummary(r, w, d)
		if !ok {
			return
		}
		data = append(data, resource)
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": data, "links": links, "meta": meta})
}

// valueMatches reports whether a filter value matches an attribute. Apple separates several values with commas, but model identifiers such as Mac15,6 contain commas themselves and Apple does not say how it tells them apart, so the whole parameter value is tried as one value before it is split.
func valueMatches(param, actual string) bool {
	return param == actual || slices.Contains(strings.Split(param, ","), actual)
}

// rangeKind is how a range filter compares a device value with a bound: valid checks the bound, compare returns the sign of device against bound and false when the device has no comparable value.
type rangeKind struct {
	valid   func(bound string) bool
	compare func(device, bound string) (int, bool)
}

var (
	dateTimeKind = rangeKind{
		valid: func(b string) bool { _, err := time.Parse(time.RFC3339, b); return err == nil },
		compare: func(device, bound string) (int, bool) {
			dt, err1 := time.Parse(time.RFC3339, device)
			bt, err2 := time.Parse(time.RFC3339, bound)
			return dt.Compare(bt), err1 == nil && err2 == nil
		},
	}
	intKind = rangeKind{
		valid: func(b string) bool { _, err := strconv.ParseInt(b, 10, 64); return err == nil },
		compare: func(device, bound string) (int, bool) {
			dn, err1 := strconv.ParseInt(device, 10, 64)
			bn, err2 := strconv.ParseInt(bound, 10, 64)
			if dn < bn {
				return -1, err1 == nil && err2 == nil
			}
			if dn > bn {
				return 1, err1 == nil && err2 == nil
			}
			return 0, err1 == nil && err2 == nil
		},
	}
	// versionKind compares dotted versions part by part as numbers, so 9.3.5 is below 15.0, which a string comparison would get wrong.
	versionKind = rangeKind{
		valid:   func(b string) bool { return b != "" },
		compare: func(device, bound string) (int, bool) { return compareVersions(device, bound), device != "" },
	}
)

func compareVersions(a, b string) int {
	ap, bp := strings.Split(a, "."), strings.Split(b, ".")
	for i := range max(len(ap), len(bp)) {
		var as, bs string
		if i < len(ap) {
			as = ap[i]
		}
		if i < len(bp) {
			bs = bp[i]
		}
		an, aerr := strconv.Atoi(as)
		bn, berr := strconv.Atoi(bs)
		if as == "" {
			an, aerr = 0, nil
		}
		if bs == "" {
			bn, berr = 0, nil
		}
		var c int
		if aerr == nil && berr == nil {
			c = an - bn
		} else {
			c = strings.Compare(as, bs)
		}
		if c != 0 {
			if c < 0 {
				return -1
			}
			return 1
		}
	}
	return 0
}

// rangeOperators are Apple's range operators, with whether a comparison result satisfies each.
var rangeOperators = map[string]func(sign int) bool{
	"GT":  func(sign int) bool { return sign > 0 },
	"GTE": func(sign int) bool { return sign >= 0 },
	"LT":  func(sign int) bool { return sign < 0 },
	"LTE": func(sign int) bool { return sign <= 0 },
}

// mdmDeviceValueFilters are the value filters listMdmDevices implements, with the device attribute each matches.
var mdmDeviceValueFilters = map[string]func(d *MdmDevice) string{
	"serialNumber":   func(d *MdmDevice) string { return d.SerialNumber },
	"deviceName":     func(d *MdmDevice) string { return d.DeviceName },
	"productFamily":  func(d *MdmDevice) string { return d.ProductFamily },
	"modelName":      func(d *MdmDevice) string { return d.ModelName },
	"model":          func(d *MdmDevice) string { return d.Model },
	"osVersion":      func(d *MdmDevice) string { return d.OsVersion },
	"platform":       func(d *MdmDevice) string { return d.Platform },
	"deviceCapacity": func(d *MdmDevice) string { return d.DeviceCapacity },
	"enrollmentType": func(d *MdmDevice) string { return d.EnrollmentType },
	"udid":           func(d *MdmDevice) string { return d.UDID },
	"buildVersion":   func(d *MdmDevice) string { return d.BuildVersion },
}

// mdmDeviceFlagFilters are the Boolean filters.
var mdmDeviceFlagFilters = map[string]func(d *MdmDevice) bool{
	"osVersionIsRelease":                 func(d *MdmDevice) bool { return d.OsVersionIsRelease },
	"isSupervised":                       func(d *MdmDevice) bool { return d.IsSupervised },
	"isAppleSilicon":                     func(d *MdmDevice) bool { return d.IsAppleSilicon },
	"isMultiUser":                        func(d *MdmDevice) bool { return d.IsMultiUser },
	"isSystemIntegrityProtectionEnabled": func(d *MdmDevice) bool { return d.IsSystemIntegrityProtectionEnabled },
	"isFirewallEnabled":                  func(d *MdmDevice) bool { return d.IsFirewallEnabled },
	"isFileVaultEnabled":                 func(d *MdmDevice) bool { return d.IsFileVaultEnabled },
}

// mdmDeviceRangeFilters are the filters with GT, GTE, LT and LTE operators, with the device value each compares and how.
var mdmDeviceRangeFilters = map[string]struct {
	kind rangeKind
	get  func(d *MdmDevice) string
}{
	"osVersion":                      {versionKind, func(d *MdmDevice) string { return d.OsVersion }},
	"lastCheckIn":                    {dateTimeKind, func(d *MdmDevice) string { return d.LastCheckInDateTime }},
	"lastEnrollment":                 {dateTimeKind, func(d *MdmDevice) string { return d.LastEnrollment }},
	"availableDeviceCapacityInBytes": {intKind, func(d *MdmDevice) string { return strconv.FormatInt(d.AvailableDeviceCapacityInBytes, 10) }},
	"deviceCapacityInBytes":          {intKind, func(d *MdmDevice) string { return strconv.FormatInt(d.DeviceCapacityInBytes, 10) }},
}

// mdmAppValueFilters and the appVersion range filter the device's installed apps. A device matches when one of its apps satisfies every app filter in the request.
var mdmAppValueFilters = map[string]func(a MdmInstalledApp) string{
	"bundleId":   func(a MdmInstalledApp) string { return a.BundleID },
	"appName":    func(a MdmInstalledApp) string { return a.AppName },
	"appVersion": func(a MdmInstalledApp) string { return a.AppVersion },
}

// mdmDeviceMatcher builds the predicate for the request's filters. It writes a 400 and returns ok=false for a filter the fake does not implement (including the exact-match forms of the date and number filters) or a bound or Boolean it cannot parse.
func (s *Server) mdmDeviceMatcher(w http.ResponseWriter, r *http.Request) (match func(d *MdmDevice) bool, ok bool) {
	var preds []func(d *MdmDevice) bool
	var appPreds []func(a MdmInstalledApp) bool
	for key, values := range r.URL.Query() {
		if !strings.HasPrefix(key, "filter[") {
			continue
		}
		name, op, hasOp := strings.Cut(strings.TrimSuffix(strings.TrimPrefix(key, "filter["), "]"), "][")
		value := values[0]
		switch {
		case !hasOp && mdmDeviceValueFilters[name] != nil:
			get := mdmDeviceValueFilters[name]
			preds = append(preds, func(d *MdmDevice) bool { return valueMatches(value, get(d)) })
		case !hasOp && mdmAppValueFilters[name] != nil:
			get := mdmAppValueFilters[name]
			appPreds = append(appPreds, func(a MdmInstalledApp) bool { return valueMatches(value, get(a)) })
		case !hasOp && mdmDeviceFlagFilters[name] != nil:
			if value != "true" && value != "false" {
				s.parameterError(w, fmt.Sprintf("'%s' is not a valid Boolean for '%s'", value, key))
				return nil, false
			}
			get := mdmDeviceFlagFilters[name]
			preds = append(preds, func(d *MdmDevice) bool { return get(d) == (value == "true") })
		case hasOp && rangeOperators[op] != nil && (mdmDeviceRangeFilters[name].get != nil || name == "appVersion"):
			kind, get := versionKind, func(d *MdmDevice) string { return "" }
			if name != "appVersion" {
				f := mdmDeviceRangeFilters[name]
				kind, get = f.kind, f.get
			}
			if !kind.valid(value) {
				s.parameterError(w, fmt.Sprintf("'%s' is not a valid value for '%s'", value, key))
				return nil, false
			}
			satisfied := rangeOperators[op]
			if name == "appVersion" {
				appPreds = append(appPreds, func(a MdmInstalledApp) bool {
					sign, ok := kind.compare(a.AppVersion, value)
					return ok && satisfied(sign)
				})
				continue
			}
			preds = append(preds, func(d *MdmDevice) bool {
				sign, ok := kind.compare(get(d), value)
				return ok && satisfied(sign)
			})
		default:
			s.parameterError(w, fmt.Sprintf("'%s' is not a filter fakeapple implements", key))
			return nil, false
		}
	}
	if len(appPreds) > 0 {
		preds = append(preds, func(d *MdmDevice) bool {
			return slices.ContainsFunc(d.InstalledApps, func(a MdmInstalledApp) bool {
				return !slices.ContainsFunc(appPreds, func(p func(a MdmInstalledApp) bool) bool { return !p(a) })
			})
		})
	}
	return func(d *MdmDevice) bool {
		return !slices.ContainsFunc(preds, func(p func(d *MdmDevice) bool) bool { return !p(d) })
	}, true
}
