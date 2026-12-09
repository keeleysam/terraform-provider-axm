// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package fakeapple

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
)

type orgDevice struct {
	serial          string
	productFamily   string
	added           string
	updated         string
	released        string
	assignedServer  string
	migration       MdmMigration
	migrationSource string
	locked          bool
	lockType        string
	order           OrgDeviceOrder
}

// OrgDeviceOrder is the purchase information of a device: orderNumber, orderDateTime (RFC 3339, "" to follow the added date) and purchaseSourceType (APPLE, RESELLER or MANUALLY_ADDED, "" for MANUALLY_ADDED).
type OrgDeviceOrder struct {
	OrderNumber        string
	OrderDateTime      string
	PurchaseSourceType string
}

// MdmMigration is a device's MDM migration state as the orgDevices attributes report it: isMdmMigrationCapable, mdmMigrationStatus (REQUESTED, STARTED, SUCCESS, FAILED or "" for none) and mdmMigrationDeadlineDateTime ("" for none).
type MdmMigration struct {
	Capable  bool
	Status   string
	Deadline string
}

// migrating reports whether a migration is in progress, the only time Apple accepts UPDATE_MDM_MIGRATION_DEADLINE and CANCEL_MDM_MIGRATION.
func (m MdmMigration) migrating() bool {
	return m.Status == "REQUESTED" || m.Status == "STARTED"
}

func (s *Server) orgDeviceRoutes() []route {
	return []route{
		{pattern: "GET /v1/orgDevices", handler: s.listOrgDevices},
		{pattern: "GET /v1/orgDevices/{id}", handler: s.getOrgDevice},
		{pattern: "GET /v1/orgDevices/{id}/relationships/assignedServer", handler: s.getAssignedServerLinkage},
		{pattern: "GET /v1/orgDevices/{id}/assignedServer", handler: s.getAssignedServer},
		{pattern: "GET /v1/orgDevices/{id}/activationLockStatus", handler: s.getActivationLockStatus},
	}
}

// AddOrgDevice adds an unassigned device to the organization. productFamily is the orgDevices attribute value, such as "iPhone", "iPad" or "Mac".
func (s *Server) AddOrgDevice(serial, productFamily string) {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.orgDevices[serial]; ok {
		s.t.Fatalf("fakeapple: device %q already exists", serial)
	}
	ts := now()
	s.orgDevices[serial] = &orgDevice{serial: serial, productFamily: productFamily, added: ts, updated: ts}
	s.orgDeviceOrder = append(s.orgDeviceOrder, serial)
}

// SetAssigned assigns a device to a server without an activity, as if done in the portal. An empty serverID unassigns it.
func (s *Server) SetAssigned(serial, serverID string) {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.mustOrgDevice(serial)
	if serverID != "" && s.liveMdmServer(serverID) == nil {
		s.t.Fatalf("fakeapple: no MDM server %q", serverID)
	}
	d.assignedServer = serverID
	d.updated = now()
}

// Assigned returns the ID of the server a device is assigned to, or "" when it is unassigned.
func (s *Server) Assigned(serial string) string {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mustOrgDevice(serial).assignedServer
}

// SetMdmMigrationCapable sets a device's isMdmMigrationCapable, which ASSIGN_DEVICES_WITH_MDM_MIGRATION_DEADLINE requires. Devices start not capable, like every device in the live test organization.
func (s *Server) SetMdmMigrationCapable(serial string, capable bool) {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.mustOrgDevice(serial)
	d.migration.Capable = capable
	d.updated = now()
}

// SetMdmMigration replaces a device's migration state, as if the migration progressed on Apple's side (for example to SUCCESS).
func (s *Server) SetMdmMigration(serial string, m MdmMigration) {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.mustOrgDevice(serial)
	d.migration = m
	d.updated = now()
}

// MdmMigration returns a device's migration state.
func (s *Server) MdmMigration(serial string) MdmMigration {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mustOrgDevice(serial).migration
}

// SetActivationLock sets a device's Activation Lock status. lockType is MDM, USER or NONE; devices start unlocked with lockType NONE.
func (s *Server) SetActivationLock(serial string, locked bool, lockType string) {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.mustOrgDevice(serial)
	d.locked = locked
	d.lockType = lockType
	d.updated = now()
}

// SetOrgDeviceOrder sets a device's order number, order date and purchase source type, which the orderNumber, orderDateTime and purchaseSourceType filters match on.
func (s *Server) SetOrgDeviceOrder(serial string, order OrgDeviceOrder) {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.mustOrgDevice(serial)
	d.order = order
	d.updated = now()
}

// SetOrgDeviceAddedToOrg sets a device's addedToOrgDateTime (RFC 3339), which the addedToOrgDateTime filter matches on.
func (s *Server) SetOrgDeviceAddedToOrg(serial, added string) {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.mustOrgDevice(serial)
	d.added = appleDateTime(added)
	d.updated = now()
}

// Released reports whether a device has been released from the organization, by a RELEASE_DEVICES activity or SetReleased.
func (s *Server) Released(serial string) bool {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mustOrgDevice(serial).released != ""
}

// SetReleased releases a device from the organization without an activity, as if done in the portal.
func (s *Server) SetReleased(serial string) {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.release(s.mustOrgDevice(serial), now())
}

/*
release takes a device out of the organization the way Apple's RELEASE_DEVICES documentation describes: device enrollment assignments are removed (the device is unassigned and any migration ends), it is unenrolled from the built-in device management service and it is removed from every blueprint.

Apple's docs say releasedFromOrgDateTime is null until the device is released and that only querying a single device supports it, so the fake keeps a released device readable by serial number with the date set, and leaves it out of the list. Apple does not document either more precisely; this is the fake's reading.
*/
func (s *Server) release(d *orgDevice, at string) {
	d.released = at
	d.updated = at
	d.assignedServer = ""
	d.endMigration()
	delete(s.mdmDevices, d.serial)
	s.mdmDeviceOrder = slices.DeleteFunc(s.mdmDeviceOrder, func(serial string) bool { return serial == d.serial })
	for _, b := range s.blueprints {
		if members, ok := b.Relationships["orgDevices"]; ok {
			b.Relationships["orgDevices"] = slices.DeleteFunc(members, func(serial string) bool { return serial == d.serial })
		}
	}
}

func (s *Server) mustOrgDevice(serial string) *orgDevice {
	s.t.Helper()
	d, ok := s.orgDevices[serial]
	if !ok {
		s.t.Fatalf("fakeapple: no device %q", serial)
	}
	return d
}

func (s *Server) orgDeviceResource(d *orgDevice) map[string]any {
	self := s.URL + "/v1/orgDevices/" + d.serial
	return map[string]any{
		"type": "orgDevices",
		"id":   d.serial,
		"attributes": map[string]any{
			"serialNumber":                 d.serial,
			"addedToOrgDateTime":           d.added,
			"releasedFromOrgDateTime":      nullable(d.released),
			"updatedDateTime":              d.updated,
			"deviceModel":                  d.productFamily,
			"productFamily":                d.productFamily,
			"productType":                  "",
			"deviceCapacity":               "",
			"partNumber":                   "",
			"orderNumber":                  d.order.OrderNumber,
			"orderDateTime":                appleDateTime(d.orderDateTime()),
			"color":                        "",
			"status":                       d.status(),
			"imei":                         []string{},
			"meid":                         []string{},
			"eid":                          "",
			"purchaseSourceId":             "",
			"purchaseSourceType":           d.purchaseSourceType(),
			"wifiMacAddress":               "",
			"bluetoothMacAddress":          "",
			"ethernetMacAddress":           []string{},
			"isMdmMigrationCapable":        d.migration.Capable,
			"mdmMigrationStatus":           nullable(d.migration.Status),
			"mdmMigrationDeadlineDateTime": nullable(d.migration.Deadline),
		},
		"relationships": map[string]any{
			"assignedServer": map[string]any{"links": map[string]any{
				"self":    self + "/relationships/assignedServer",
				"related": self + "/assignedServer",
			}},
			"activationLockStatus": map[string]any{"links": map[string]any{"related": self + "/activationLockStatus"}},
			"appleCareCoverage":    map[string]any{"links": map[string]any{"related": self + "/appleCareCoverage"}},
		},
		"links": map[string]any{"self": self},
	}
}

// purchaseSourceType is the device's purchase source type, MANUALLY_ADDED unless an order says otherwise.
func (d *orgDevice) purchaseSourceType() string {
	if d.order.PurchaseSourceType == "" {
		return "MANUALLY_ADDED"
	}
	return d.order.PurchaseSourceType
}

// orderDateTime is the device's order date, which follows the added date unless an order sets one.
func (d *orgDevice) orderDateTime() string {
	if d.order.OrderDateTime == "" {
		return d.added
	}
	return d.order.OrderDateTime
}

// orgDeviceValueFilters are the value filters listOrgDevices implements, each with the device value it matches. A value list is comma-separated, as Apple documents.
var orgDeviceValueFilters = map[string]func(d *orgDevice) string{
	"filter[serialNumber]":       func(d *orgDevice) string { return d.serial },
	"filter[productFamily]":      func(d *orgDevice) string { return d.productFamily },
	"filter[purchaseSourceType]": func(d *orgDevice) string { return d.purchaseSourceType() },
	"filter[orderNumber]":        func(d *orgDevice) string { return d.order.OrderNumber },
	"filter[status]":             func(d *orgDevice) string { return d.status() },
}

// orgDeviceDateFilters are the date fields with range operators, each with the device value it matches.
var orgDeviceDateFilters = map[string]func(d *orgDevice) string{
	"addedToOrgDateTime": func(d *orgDevice) string { return d.added },
	"orderDateTime":      func(d *orgDevice) string { return d.orderDateTime() },
}

// orgDeviceRangeOperators are Apple's range operators, with the comparison each applies to the device value against the filter bound.
var orgDeviceRangeOperators = map[string]func(device, bound time.Time) bool{
	"GT":  func(device, bound time.Time) bool { return device.After(bound) },
	"GTE": func(device, bound time.Time) bool { return !device.Before(bound) },
	"LT":  func(device, bound time.Time) bool { return device.Before(bound) },
	"LTE": func(device, bound time.Time) bool { return !device.After(bound) },
}

func (d *orgDevice) status() string {
	if d.assignedServer != "" {
		return "ASSIGNED"
	}
	return "UNASSIGNED"
}

// orgDeviceMatcher builds the predicate for the request's filters. It writes a 400 and returns ok=false for a filter the fake does not implement or a date it cannot parse.
func (s *Server) orgDeviceMatcher(w http.ResponseWriter, r *http.Request) (match func(d *orgDevice) bool, ok bool) {
	var preds []func(d *orgDevice) bool
	for key, values := range r.URL.Query() {
		if !strings.HasPrefix(key, "filter[") {
			continue
		}
		if get, known := orgDeviceValueFilters[key]; known {
			wanted := strings.Split(values[0], ",")
			preds = append(preds, func(d *orgDevice) bool { return slices.Contains(wanted, get(d)) })
			continue
		}
		field, op, found := strings.Cut(strings.TrimSuffix(strings.TrimPrefix(key, "filter["), "]"), "][")
		get, knownField := orgDeviceDateFilters[field]
		compare, knownOp := orgDeviceRangeOperators[op]
		if !found || !knownField || !knownOp {
			s.parameterError(w, fmt.Sprintf("'%s' is not a filter fakeapple implements", key))
			return nil, false
		}
		bound, err := time.Parse(time.RFC3339, values[0])
		if err != nil {
			s.parameterError(w, fmt.Sprintf("'%s' is not a valid date-time for '%s'", values[0], key))
			return nil, false
		}
		preds = append(preds, func(d *orgDevice) bool {
			t, err := time.Parse(time.RFC3339, get(d))
			return err == nil && compare(t, bound)
		})
	}
	return func(d *orgDevice) bool {
		return !slices.ContainsFunc(preds, func(p func(d *orgDevice) bool) bool { return !p(d) })
	}, true
}

func (s *Server) listOrgDevices(w http.ResponseWriter, r *http.Request) {
	match, ok := s.orgDeviceMatcher(w, r)
	if !ok {
		return
	}
	var devices []*orgDevice
	for _, serial := range s.orgDeviceOrder {
		if d := s.orgDevices[serial]; d.released == "" && match(d) {
			devices = append(devices, d)
		}
	}
	start, end, meta, links, ok := s.paginate(w, r, len(devices))
	if !ok {
		return
	}
	data := []any{}
	for _, d := range devices[start:end] {
		data = append(data, s.orgDeviceResource(d))
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": data, "links": links, "meta": meta})
}

func (s *Server) getOrgDevice(w http.ResponseWriter, r *http.Request) {
	d, ok := s.orgDevices[r.PathValue("id")]
	if !ok {
		s.notFound(w, "orgDevices", r.PathValue("id"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": s.orgDeviceResource(d), "links": map[string]any{"self": s.URL + r.URL.Path}})
}

// getAssignedServerLinkage returns 404 for an unassigned device, as Apple does (verified live).
func (s *Server) getAssignedServerLinkage(w http.ResponseWriter, r *http.Request) {
	d, ok := s.orgDevices[r.PathValue("id")]
	if !ok {
		s.notFound(w, "orgDevices", r.PathValue("id"))
		return
	}
	if d.assignedServer == "" {
		s.writeError(w, http.StatusNotFound, "NOT_FOUND", "The specified resource does not exist", "There is no assignedServer relationship for orgDevices with id '"+d.serial+"'")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data": map[string]any{"type": "mdmServers", "id": d.assignedServer},
		"links": map[string]any{
			"self":    s.URL + r.URL.Path,
			"related": s.URL + "/v1/orgDevices/" + d.serial + "/assignedServer",
		},
	})
}

func (s *Server) getAssignedServer(w http.ResponseWriter, r *http.Request) {
	d, ok := s.orgDevices[r.PathValue("id")]
	if !ok {
		s.notFound(w, "orgDevices", r.PathValue("id"))
		return
	}
	m := s.liveMdmServer(d.assignedServer)
	if m == nil {
		s.writeError(w, http.StatusNotFound, "NOT_FOUND", "The specified resource does not exist", "There is no assignedServer for orgDevices with id '"+d.serial+"'")
		return
	}
	s.writeMdmServer(w, http.StatusOK, m, nil, s.URL+r.URL.Path)
}

func (s *Server) getActivationLockStatus(w http.ResponseWriter, r *http.Request) {
	d, ok := s.orgDevices[r.PathValue("id")]
	if !ok {
		s.notFound(w, "orgDevices", r.PathValue("id"))
		return
	}
	lockType := d.lockType
	if lockType == "" {
		lockType = "NONE"
	}
	self := s.URL + r.URL.Path
	writeJSON(w, http.StatusOK, map[string]any{
		"data": map[string]any{
			"type":       "activationLockStatus",
			"id":         d.serial,
			"attributes": map[string]any{"isLocked": d.locked, "lockType": lockType},
			"links":      map[string]any{"self": self},
		},
		"links": map[string]any{"self": self},
	})
}

// nullable renders "" as JSON null.
func nullable(v string) any {
	if v == "" {
		return nil
	}
	return v
}
