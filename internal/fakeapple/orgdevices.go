// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package fakeapple

import (
	"net/http"
	"slices"
	"strings"
)

type orgDevice struct {
	serial          string
	productFamily   string
	added           string
	updated         string
	assignedServer  string
	migration       MdmMigration
	migrationSource string
	locked          bool
	lockType        string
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
	status := "UNASSIGNED"
	if d.assignedServer != "" {
		status = "ASSIGNED"
	}
	return map[string]any{
		"type": "orgDevices",
		"id":   d.serial,
		"attributes": map[string]any{
			"serialNumber":                 d.serial,
			"addedToOrgDateTime":           d.added,
			"releasedFromOrgDateTime":      nil,
			"updatedDateTime":              d.updated,
			"deviceModel":                  d.productFamily,
			"productFamily":                d.productFamily,
			"productType":                  "",
			"deviceCapacity":               "",
			"partNumber":                   "",
			"orderNumber":                  "",
			"orderDateTime":                d.added,
			"color":                        "",
			"status":                       status,
			"imei":                         []string{},
			"meid":                         []string{},
			"eid":                          "",
			"purchaseSourceId":             "",
			"purchaseSourceType":           "MANUALLY_ADDED",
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

func (s *Server) listOrgDevices(w http.ResponseWriter, r *http.Request) {
	if s.unknownFilter(w, r, "filter[serialNumber]") {
		return
	}
	var wanted []string
	if v := r.URL.Query().Get("filter[serialNumber]"); v != "" {
		wanted = strings.Split(v, ",")
	}
	var devices []*orgDevice
	for _, serial := range s.orgDeviceOrder {
		if wanted == nil || slices.Contains(wanted, serial) {
			devices = append(devices, s.orgDevices[serial])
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
