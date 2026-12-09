// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package fakeapple

import (
	"fmt"
	"net/http"
	"strings"
)

type activity struct {
	id           string
	activityType string
	serverID     string
	serials      []string
	outcome      string
	created      string
	completed    string
	polls        int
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

// SetActivityOutcome sets the subStatus that activities created from now on finish with. The default is COMPLETED_WITH_SUCCESS, which applies the activity to every device; any other value changes nothing. A value starting with COMPLETED finishes with status COMPLETED, anything else with status FAILED.
func (s *Server) SetActivityOutcome(subStatus string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.activityOutcome = subStatus
}

// listActivities reproduces Apple's refusal to list activities (verified live, body verbatim apart from the id).
func (s *Server) listActivities(w http.ResponseWriter, r *http.Request) {
	s.writeError(w, http.StatusForbidden, "FORBIDDEN_ERROR", "The given operation is not allowed", "The resource 'orgDeviceActivities' does not allow 'GET_COLLECTION'. Allowed operations are: CREATE, GET_INSTANCE")
}

// createActivity accepts ASSIGN_DEVICES and UNASSIGN_DEVICES. Nothing changes until the activity completes on its second GET. Other activity types are refused until a later task models them.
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
	switch d.Attributes.ActivityType {
	case "ASSIGN_DEVICES", "UNASSIGN_DEVICES":
	case "":
		s.entityError(w, "ATTRIBUTE.REQUIRED", "The attribute 'activityType' is required")
		return
	default:
		s.entityError(w, "ATTRIBUTE.INVALID", fmt.Sprintf("activityType '%s' is not implemented by fakeapple", d.Attributes.ActivityType))
		return
	}
	if d.Relationships.MdmServer == nil {
		s.entityError(w, "RELATIONSHIP.REQUIRED", "The relationship 'mdmServer' is required for "+d.Attributes.ActivityType)
		return
	}
	server := d.Relationships.MdmServer.Data
	if server.Type != "mdmServers" || s.liveMdmServer(server.ID) == nil {
		s.entityError(w, "RELATIONSHIP.INVALID", fmt.Sprintf("There is no resource of type 'mdmServers' with id '%s'", server.ID))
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
		activityType: d.Attributes.ActivityType,
		serverID:     server.ID,
		serials:      serials,
		outcome:      s.activityOutcome,
		created:      now(),
	}
	s.activities[a.id] = a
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
	if a.polls >= 2 && a.completed == "" {
		s.completeActivity(a)
	}
	s.writeActivity(w, http.StatusOK, a, s.URL+r.URL.Path)
}

func (s *Server) completeActivity(a *activity) {
	a.completed = now()
	if a.outcome != "COMPLETED_WITH_SUCCESS" {
		return
	}
	for _, serial := range a.serials {
		d := s.orgDevices[serial]
		switch a.activityType {
		case "ASSIGN_DEVICES":
			d.assignedServer = a.serverID
		case "UNASSIGN_DEVICES":
			if d.assignedServer == a.serverID {
				d.assignedServer = ""
			}
		}
		d.updated = a.completed
	}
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
		attrs["status"] = "FAILED"
		if strings.HasPrefix(a.outcome, "COMPLETED") {
			attrs["status"] = "COMPLETED"
		}
		attrs["subStatus"] = a.outcome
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
		if a.outcome == "COMPLETED_WITH_SUCCESS" {
			fmt.Fprintf(&b, "%s,SUCCESS,\n", serial)
		} else {
			fmt.Fprintf(&b, "%s,FAILED,%s\n", serial, a.outcome)
		}
	}
	w.Header().Set("Content-Type", "text/csv")
	_, _ = w.Write([]byte(b.String()))
}
