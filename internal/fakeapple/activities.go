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

// maxMigrationDeadline is how far ahead Apple accepts an MDM migration deadline.
const maxMigrationDeadline = 90 * 24 * time.Hour

type activity struct {
	id           string
	activityType string
	serverID     string
	deadline     string
	serials      []string
	outcome      string
	failures     map[string]string
	created      string
	completed    string
	polls        int
	status       string
}

// Activity is an organization device activity as the provider sent it, plus how it finished. Deadline is activityTypeMetadata.mdmMigrationDeadlineDateTime exactly as sent, ServerID the mdmServer relationship ("" when absent), and SubStatus "" until the activity completes.
type Activity struct {
	ID           string
	ActivityType string
	ServerID     string
	Deadline     string
	Serials      []string
	SubStatus    string
}

type activityLinkage struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

type activityRequest struct {
	Data struct {
		Type       string `json:"type"`
		Attributes struct {
			ActivityType         string `json:"activityType"`
			ActivityTypeMetadata *struct {
				MdmMigrationDeadlineDateTime string `json:"mdmMigrationDeadlineDateTime"`
			} `json:"activityTypeMetadata"`
		} `json:"attributes"`
		Relationships struct {
			MdmServer *struct {
				Data activityLinkage `json:"data"`
			} `json:"mdmServer"`
			Devices struct {
				Data []activityLinkage `json:"data"`
			} `json:"devices"`
		} `json:"relationships"`
	} `json:"data"`
}

func (s *Server) activityRoutes() []route {
	return []route{
		{pattern: "GET /v1/orgDeviceActivities", handler: s.listActivities},
		{pattern: "POST /v1/orgDeviceActivities", handler: s.createActivity},
		{pattern: "GET /v1/orgDeviceActivities/{id}", handler: s.getActivity},
		{pattern: "GET /activityLogs/{id}", handler: s.getActivityLog, public: true},
	}
}

/*
SetActivityOutcome sets the subStatus that activities created from now on finish with. A value starting with COMPLETED finishes with status COMPLETED, anything else with status FAILED.

The default, COMPLETED_WITH_SUCCESS, applies the activity to every device that qualifies; a device that does not (for example one that is not migration capable, for ASSIGN_DEVICES_WITH_MDM_MIGRATION_DEADLINE) fails on its own and the activity finishes COMPLETED_WITH_ERROR, with the failed serial in the log. Any other value fails every device and changes nothing.
*/
func (s *Server) SetActivityOutcome(subStatus string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.activityOutcome = subStatus
}

// HoldActivities stops activities from completing while held, so they stay IN_PROGRESS however often they are polled, for testing timeouts and cancellation. Releasing the hold lets the next poll complete them.
func (s *Server) HoldActivities(held bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.activitiesHeld = held
}

// AddFinishedActivity stores an activity that ended with the given status and subStatus, which should be values Apple documents (status COMPLETED, STOPPED or FAILED, subStatus such as COMPLETED_WITH_SUCCESS, COMPLETED_WITH_ERROR, COMPLETED_WITH_FAILURE or STOPPING), and returns its ID. Unlike activities the provider creates, it has no devices and reads back as finished from the first GET.
func (s *Server) AddFinishedActivity(status, subStatus string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := &activity{id: newUUID(), activityType: "ASSIGN_DEVICES", outcome: subStatus, status: status, created: now(), completed: now(), failures: map[string]string{}}
	s.activities[a.id] = a
	s.activityOrder = append(s.activityOrder, a.id)
	return a.id
}

// Activities returns every activity created so far, in order.
func (s *Server) Activities() []Activity {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Activity, 0, len(s.activityOrder))
	for _, id := range s.activityOrder {
		a := s.activities[id]
		subStatus := ""
		if a.completed != "" {
			subStatus = a.subStatus()
		}
		out = append(out, Activity{
			ID:           a.id,
			ActivityType: a.activityType,
			ServerID:     a.serverID,
			Deadline:     a.deadline,
			Serials:      slices.Clone(a.serials),
			SubStatus:    subStatus,
		})
	}
	return out
}

// listActivities reproduces Apple's refusal to list activities (verified live, body verbatim apart from the id).
func (s *Server) listActivities(w http.ResponseWriter, r *http.Request) {
	s.writeError(w, http.StatusForbidden, "FORBIDDEN_ERROR", "The given operation is not allowed", "The resource 'orgDeviceActivities' does not allow 'GET_COLLECTION'. Allowed operations are: CREATE, GET_INSTANCE")
}

/*
createActivity accepts ASSIGN_DEVICES and UNASSIGN_DEVICES (both need the mdmServer relationship), ASSIGN_DEVICES_WITH_MDM_MIGRATION_DEADLINE (mdmServer and a deadline), UPDATE_MDM_MIGRATION_DEADLINE (a deadline) and CANCEL_MDM_MIGRATION, which need no mdmServer, and RELEASE_DEVICES, which needs neither an mdmServer nor a deadline. A deadline must be RFC 3339 and at most 90 days ahead, and is refused on the other types. Nothing changes until the activity completes on its second GET. Other types are refused as not implemented.
*/
func (s *Server) createActivity(w http.ResponseWriter, r *http.Request) {
	var req activityRequest
	if !s.decodeBody(w, r, &req) {
		return
	}
	d := req.Data
	if d.Type != "orgDeviceActivities" {
		s.entityError(w, "INCORRECT_TYPE", fmt.Sprintf("'%s' is not the expected type 'orgDeviceActivities'", d.Type))
		return
	}
	activityType := d.Attributes.ActivityType
	var needsServer, needsDeadline bool
	switch activityType {
	case "ASSIGN_DEVICES", "UNASSIGN_DEVICES":
		needsServer = true
	case "ASSIGN_DEVICES_WITH_MDM_MIGRATION_DEADLINE":
		needsServer, needsDeadline = true, true
	case "UPDATE_MDM_MIGRATION_DEADLINE":
		needsDeadline = true
	case "CANCEL_MDM_MIGRATION", "RELEASE_DEVICES":
	case "":
		s.entityError(w, "ATTRIBUTE.REQUIRED", "The attribute 'activityType' is required")
		return
	default:
		s.entityError(w, "ATTRIBUTE.INVALID", fmt.Sprintf("activityType '%s' is not implemented by fakeapple", activityType))
		return
	}

	deadline := ""
	if m := d.Attributes.ActivityTypeMetadata; m != nil {
		deadline = m.MdmMigrationDeadlineDateTime
	}
	switch {
	case needsDeadline && deadline == "":
		s.entityError(w, "ATTRIBUTE.REQUIRED", "The attribute 'activityTypeMetadata.mdmMigrationDeadlineDateTime' is required for "+activityType)
		return
	case !needsDeadline && d.Attributes.ActivityTypeMetadata != nil:
		s.entityError(w, "ATTRIBUTE.INVALID", "The attribute 'activityTypeMetadata' is not allowed for "+activityType)
		return
	case needsDeadline:
		t, err := time.Parse(time.RFC3339, deadline)
		if err != nil {
			s.entityError(w, "ATTRIBUTE.INVALID", fmt.Sprintf("'%s' is not a valid mdmMigrationDeadlineDateTime", deadline))
			return
		}
		if t.After(time.Now().Add(maxMigrationDeadline)) {
			s.entityError(w, "ATTRIBUTE.INVALID", "mdmMigrationDeadlineDateTime must be at most 90 days in the future")
			return
		}
	}

	serverID := ""
	if activityType == "RELEASE_DEVICES" && d.Relationships.MdmServer != nil {
		s.entityError(w, "RELATIONSHIP.INVALID", "The relationship 'mdmServer' is not allowed for RELEASE_DEVICES")
		return
	}
	if d.Relationships.MdmServer != nil {
		server := d.Relationships.MdmServer.Data
		if server.Type != "mdmServers" || s.liveMdmServer(server.ID) == nil {
			s.entityError(w, "RELATIONSHIP.INVALID", fmt.Sprintf("There is no resource of type 'mdmServers' with id '%s'", server.ID))
			return
		}
		serverID = server.ID
	} else if needsServer {
		s.entityError(w, "RELATIONSHIP.REQUIRED", "The relationship 'mdmServer' is required for "+activityType)
		return
	}
	if len(d.Relationships.Devices.Data) == 0 {
		s.entityError(w, "RELATIONSHIP.REQUIRED", "The relationship 'devices' is required")
		return
	}
	serials := make([]string, 0, len(d.Relationships.Devices.Data))
	for _, dev := range d.Relationships.Devices.Data {
		if _, ok := s.orgDevices[dev.ID]; dev.Type != "orgDevices" || !ok {
			s.entityError(w, "RELATIONSHIP.INVALID", fmt.Sprintf("There is no resource of type 'orgDevices' with id '%s'", dev.ID))
			return
		}
		serials = append(serials, dev.ID)
	}

	a := &activity{
		id:           newUUID(),
		activityType: activityType,
		serverID:     serverID,
		deadline:     deadline,
		serials:      serials,
		outcome:      s.activityOutcome,
		created:      now(),
	}
	s.activities[a.id] = a
	s.activityOrder = append(s.activityOrder, a.id)
	s.writeActivity(w, http.StatusCreated, a, s.URL+"/v1/orgDeviceActivities")
}

// getActivity reports IN_PROGRESS on the first poll and completes the activity on the second, applying it to the devices when the outcome is COMPLETED_WITH_SUCCESS.
func (s *Server) getActivity(w http.ResponseWriter, r *http.Request) {
	a, ok := s.activities[r.PathValue("id")]
	if !ok {
		s.notFound(w, "orgDeviceActivities", r.PathValue("id"))
		return
	}
	a.polls++
	if a.polls >= 2 && a.completed == "" && !s.activitiesHeld {
		s.completeActivity(a)
	}
	s.writeActivity(w, http.StatusOK, a, s.URL+r.URL.Path)
}

/*
completeActivity finishes an activity. With a forced outcome other than COMPLETED_WITH_SUCCESS every device fails and nothing changes. Otherwise each device is checked on its own (migration capable for ASSIGN_DEVICES_WITH_MDM_MIGRATION_DEADLINE, a migration in progress for UPDATE_MDM_MIGRATION_DEADLINE and CANCEL_MDM_MIGRATION), the ones that qualify are changed and the rest fail.

A migration assignment moves the device to the destination at once with status REQUESTED, as the source MDM sees the device leave its list. Canceling puts the device back on the server it was on before the migration (the fake's guess at Apple's behavior, which could not be verified without a migration capable device). A plain assignment or unassignment ends any migration.

RELEASE_DEVICES releases each device that is still in the organization (see release). A device that was already released fails on its own with DEVICE_NOT_IN_ORGANIZATION, the fake's guess at an outcome Apple does not document.
*/
func (s *Server) completeActivity(a *activity) {
	a.completed = now()
	a.failures = map[string]string{}
	if a.outcome != "COMPLETED_WITH_SUCCESS" {
		for _, serial := range a.serials {
			a.failures[serial] = a.outcome
		}
		return
	}
	for _, serial := range a.serials {
		d := s.orgDevices[serial]
		switch a.activityType {
		case "ASSIGN_DEVICES":
			d.assignedServer = a.serverID
			d.endMigration()
		case "UNASSIGN_DEVICES":
			if d.assignedServer == a.serverID {
				d.assignedServer = ""
				d.endMigration()
			}
		case "ASSIGN_DEVICES_WITH_MDM_MIGRATION_DEADLINE":
			if !d.migration.Capable || d.assignedServer == "" || d.assignedServer == a.serverID {
				a.failures[serial] = "DEVICE_NOT_ELIGIBLE_FOR_MDM_MIGRATION"
				continue
			}
			d.migrationSource = d.assignedServer
			d.assignedServer = a.serverID
			d.migration.Status = "REQUESTED"
			d.migration.Deadline = appleDateTime(a.deadline)
		case "UPDATE_MDM_MIGRATION_DEADLINE":
			if !d.migration.migrating() {
				a.failures[serial] = "NO_MDM_MIGRATION_IN_PROGRESS"
				continue
			}
			d.migration.Deadline = appleDateTime(a.deadline)
		case "RELEASE_DEVICES":
			if d.released != "" {
				a.failures[serial] = "DEVICE_NOT_IN_ORGANIZATION"
				continue
			}
			s.release(d, a.completed)
			continue
		case "CANCEL_MDM_MIGRATION":
			if !d.migration.migrating() {
				a.failures[serial] = "NO_MDM_MIGRATION_IN_PROGRESS"
				continue
			}
			if d.migrationSource != "" {
				d.assignedServer = d.migrationSource
			}
			d.endMigration()
		}
		d.updated = a.completed
	}
}

// endMigration clears a device's migration status and deadline. Capability is left as it is.
func (d *orgDevice) endMigration() {
	d.migration.Status = ""
	d.migration.Deadline = ""
	d.migrationSource = ""
}

// appleDateTime renders an RFC 3339 time the way Apple writes date-times: UTC with milliseconds.
func appleDateTime(v string) string {
	t, err := time.Parse(time.RFC3339, v)
	if err != nil {
		return v
	}
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}

// subStatus is the activity's final subStatus: the forced outcome, or COMPLETED_WITH_ERROR when some devices failed on their own.
func (a *activity) subStatus() string {
	if a.outcome == "COMPLETED_WITH_SUCCESS" && len(a.failures) > 0 {
		return "COMPLETED_WITH_ERROR"
	}
	return a.outcome
}

func (s *Server) writeActivity(w http.ResponseWriter, status int, a *activity, self string) {
	attrs := map[string]any{
		"status":            "IN_PROGRESS",
		"subStatus":         "SUBMITTED",
		"createdDateTime":   a.created,
		"completedDateTime": nil,
		"downloadUrl":       nil,
	}
	if a.completed != "" {
		subStatus := a.subStatus()
		attrs["status"] = "FAILED"
		if strings.HasPrefix(subStatus, "COMPLETED") {
			attrs["status"] = "COMPLETED"
		}
		if a.status != "" {
			attrs["status"] = a.status
		}
		attrs["subStatus"] = subStatus
		attrs["completedDateTime"] = a.completed
		attrs["downloadUrl"] = s.URL + "/activityLogs/" + a.id + "?X-Amz-Signature=fake"
	}
	writeJSON(w, status, map[string]any{
		"data": map[string]any{
			"type":       "orgDeviceActivities",
			"id":         a.id,
			"attributes": attrs,
			"links":      map[string]any{"self": s.URL + "/v1/orgDeviceActivities/" + a.id},
		},
		"links": map[string]any{"self": self},
	})
}

// getActivityLog serves the CSV behind a completed activity's downloadUrl. The layout (a short preamble, then rows under a serial_number,operation_status,operation_substatus header) is the fake's approximation of Apple's log, matching what the provider's parser looks for.
func (s *Server) getActivityLog(w http.ResponseWriter, r *http.Request) {
	a, ok := s.activities[r.PathValue("id")]
	if !ok || a.completed == "" {
		http.NotFound(w, r)
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Activity ID,%s\nActivity Type,%s\n\nserial_number,operation_status,operation_substatus\n", a.id, a.activityType)
	for _, serial := range a.serials {
		if reason, failed := a.failures[serial]; failed {
			fmt.Fprintf(&b, "%s,FAILED,%s\n", serial, reason)
		} else {
			fmt.Fprintf(&b, "%s,SUCCESS,\n", serial)
		}
	}
	w.Header().Set("Content-Type", "text/csv")
	_, _ = w.Write([]byte(b.String()))
}
