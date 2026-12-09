// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package fakeapple

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
)

// CommandError is one entry of a device's error chain.
type CommandError struct {
	Description string
	Code        int
	Domain      string
}

// CommandDevice is how one target device responded to a command. Status is Pending, Acknowledged or Error, as Apple writes them. RespondedAt is empty while the device has not responded.
type CommandDevice struct {
	Serial      string
	Status      string
	RespondedAt string
	Errors      []CommandError
}

// CommandExecutionSeed describes a command execution that already exists at Apple, for tests of the read side. Error is the execution-level error message, empty for none. CreatedDateTime defaults to now.
type CommandExecutionSeed struct {
	CommandType     string
	Channel         string
	CreatedDateTime string
	Error           string
	Devices         []CommandDevice
}

// CommandExecutionRequest is a command execution created through POST /v1/mdmCommandExecutions, as the request described it. Params is the commandParam object (nil when the request had none).
type CommandExecutionRequest struct {
	ID            string
	CommandType   string
	Channel       string
	SerialNumbers []string
	Params        map[string]any
}

type commandOutcome struct {
	status string
	errors []CommandError
}

// commandExecution is a stored execution. Seeded executions (AddMdmCommandExecution) report Devices as they are. Created ones start with every accepted device Pending and switch to final on their second poll, the way the fake's activities complete on their second poll.
type commandExecution struct {
	id      string
	created string
	CommandExecutionSeed

	request  *CommandExecutionRequest
	accepted int
	rejected int
	polls    int
	final    []CommandDevice
}

// mdmCommandTypes are Apple's MdmCommandType values.
var mdmCommandTypes = []string{"DEVICE_LOCK", "ERASE_DEVICE", "CLEAR_PASSCODE", "SET_RECOVERY_LOCK", "ROTATE_FILE_VAULT_KEY", "SET_FIRMWARE_PASSWORD", "ENABLE_LOST_MODE", "DISABLE_LOST_MODE", "PLAY_LOST_MODE_SOUND"}

// mdmCommandParamTypes maps each MdmCommandParams member to the command types Apple's documentation says it applies to. The boolean members are preserveDataPlan and disallowProximitySetup; the rest are strings.
var mdmCommandParamTypes = map[string][]string{
	"message":                {"DEVICE_LOCK", "ENABLE_LOST_MODE"},
	"phoneNumber":            {"DEVICE_LOCK", "ENABLE_LOST_MODE"},
	"newPassword":            {"SET_RECOVERY_LOCK", "SET_FIRMWARE_PASSWORD"},
	"currentPassword":        {"SET_RECOVERY_LOCK", "SET_FIRMWARE_PASSWORD"},
	"preserveDataPlan":       {"ERASE_DEVICE"},
	"disallowProximitySetup": {"ERASE_DEVICE"},
	"keyType":                {"ROTATE_FILE_VAULT_KEY"},
	"password":               {"SET_FIRMWARE_PASSWORD"},
	"footnote":               {"ENABLE_LOST_MODE"},
}

const maxCommandTargets = 100

type mdmCommandExecutionCreateRequest struct {
	Data struct {
		Type       string `json:"type"`
		Attributes struct {
			CommandType string `json:"commandType"`
			Channel     string `json:"channel"`
			Targets     []struct {
				SerialNumber string `json:"serialNumber"`
			} `json:"targets"`
			CommandParam map[string]any `json:"commandParam"`
		} `json:"attributes"`
	} `json:"data"`
}

func (s *Server) mdmCommandRoutes() []route {
	return []route{
		{pattern: "POST /v1/mdmCommandExecutions", handler: s.createMdmCommandExecution},
		{pattern: "GET /v1/mdmCommandExecutions/{id}", handler: s.getMdmCommandExecution},
	}
}

// SetCommandOutcome sets how a device answers the commands created after this call: Acknowledged (the default), Error with the given error chain, or Pending, which never answers (an offline device).
func (s *Server) SetCommandOutcome(serial, status string, errs ...CommandError) {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if !slices.Contains([]string{"Pending", "Acknowledged", "Error"}, status) {
		s.t.Fatalf("fakeapple: command outcome %q is not Pending, Acknowledged or Error", status)
	}
	s.commandOutcomes[serial] = commandOutcome{status: status, errors: errs}
}

// SetCommandCountsOmitted makes later create responses leave out devicesAccepted and devicesRejected, which Apple documents as optional, so tests can cover a response without them.
func (s *Server) SetCommandCountsOmitted(omit bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.commandCountsOmitted = omit
}

// CommandExecutions returns the command executions created through the API, in request order.
func (s *Server) CommandExecutions() []CommandExecutionRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []CommandExecutionRequest{}
	for _, id := range s.commandExecutionOrder {
		r := *s.commandExecutions[id].request
		r.SerialNumbers = slices.Clone(r.SerialNumbers)
		r.Params = maps.Clone(r.Params)
		out = append(out, r)
	}
	return out
}

// AddMdmCommandExecution stores a command execution and returns its ID, for tests of the read side; it reports Devices as given on every poll.
func (s *Server) AddMdmCommandExecution(seed CommandExecutionSeed) string {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range seed.Devices {
		if !slices.Contains([]string{"Pending", "Acknowledged", "Error"}, d.Status) {
			s.t.Fatalf("fakeapple: command device status %q is not Pending, Acknowledged or Error", d.Status)
		}
	}
	e := &commandExecution{id: randomHex(16), created: seed.CreatedDateTime, CommandExecutionSeed: seed}
	if e.created == "" {
		e.created = now()
	}
	s.commandExecutions[e.id] = e
	return e.id
}

func (s *Server) commandExecutionResource(e *commandExecution) map[string]any {
	summary := map[string]any{"total": len(e.Devices), "pending": 0, "acknowledged": 0, "error": 0}
	devices := []any{}
	for _, d := range e.Devices {
		switch d.Status {
		case "Pending":
			summary["pending"] = summary["pending"].(int) + 1
		case "Acknowledged":
			summary["acknowledged"] = summary["acknowledged"].(int) + 1
		default:
			summary["error"] = summary["error"].(int) + 1
		}
		device := map[string]any{"serialNumber": d.Serial, "status": d.Status}
		if d.RespondedAt != "" {
			device["respondedAtDateTime"] = d.RespondedAt
		}
		if len(d.Errors) > 0 {
			chain := []any{}
			for _, c := range d.Errors {
				chain = append(chain, map[string]any{"localizedDescription": c.Description, "errorCode": c.Code, "errorDomain": c.Domain})
			}
			device["errorChain"] = chain
		}
		devices = append(devices, device)
	}
	attrs := map[string]any{
		"commandType":     e.CommandType,
		"channel":         e.Channel,
		"createdDateTime": e.created,
		"statusSummary":   summary,
		"perDeviceStatus": devices,
	}
	if e.Error != "" {
		attrs["error"] = e.Error
	}
	return map[string]any{
		"type":       "mdmCommandExecutions",
		"id":         e.id,
		"attributes": attrs,
		"links":      map[string]any{"self": s.URL + "/v1/mdmCommandExecutions/" + e.id},
	}
}

/*
createMdmCommandExecution implements Apple's "Execute a Device Management Command". It checks what Apple documents (type, the required commandType, channel and targets, at most 100 targets, ENABLE_LOST_MODE needing message or phoneNumber) and, stricter than Apple documents, refuses a commandParam member that does not apply to the command type, an undocumented member, or a channel other than "DEVICE", so provider bugs fail loudly.

Apple sends commands only to devices on its built-in device management, so a serial number the fake has no MdmDevice for is counted in devicesRejected and left out of perDeviceStatus. The 201 body carries only commandType, channel, devicesAccepted and devicesRejected, as in Apple's example.
*/
func (s *Server) createMdmCommandExecution(w http.ResponseWriter, r *http.Request) {
	var req mdmCommandExecutionCreateRequest
	if !s.decodeBody(w, r, &req) {
		return
	}
	attrs := req.Data.Attributes
	switch {
	case req.Data.Type != "mdmCommandExecutions":
		s.entityError(w, "INCORRECT_TYPE", fmt.Sprintf("'%s' is not the expected type 'mdmCommandExecutions'", req.Data.Type))
		return
	case attrs.CommandType == "":
		s.entityError(w, "ATTRIBUTE.REQUIRED", "The attribute 'commandType' is required")
		return
	case !slices.Contains(mdmCommandTypes, attrs.CommandType):
		s.entityError(w, "ATTRIBUTE.INVALID", fmt.Sprintf("'%s' is not a valid value for the attribute 'commandType'", attrs.CommandType))
		return
	case attrs.Channel == "":
		s.entityError(w, "ATTRIBUTE.REQUIRED", "The attribute 'channel' is required")
		return
	case attrs.Channel != "DEVICE":
		s.entityError(w, "ATTRIBUTE.INVALID", fmt.Sprintf("'%s' is not a valid value for the attribute 'channel'", attrs.Channel))
		return
	case len(attrs.Targets) == 0:
		s.entityError(w, "ATTRIBUTE.REQUIRED", "The attribute 'targets' is required")
		return
	case len(attrs.Targets) > maxCommandTargets:
		s.entityError(w, "ATTRIBUTE.INVALID", fmt.Sprintf("There is a max limit of %d serial numbers", maxCommandTargets))
		return
	}
	keys := slices.Sorted(maps.Keys(attrs.CommandParam))
	for _, key := range keys {
		applies, known := mdmCommandParamTypes[key]
		if !known {
			s.writeError(w, http.StatusBadRequest, "ENTITY_ERROR.INVALID", "The request entity is invalid", fmt.Sprintf("fakeapple could not decode the request body: unknown commandParam member %q", key))
			return
		}
		value := attrs.CommandParam[key]
		_, isBool := value.(bool)
		_, isString := value.(string)
		if (key == "preserveDataPlan" || key == "disallowProximitySetup") != isBool || (!isBool && !isString) {
			s.entityError(w, "ATTRIBUTE.INVALID", fmt.Sprintf("The commandParam member '%s' has the wrong type", key))
			return
		}
		if !slices.Contains(applies, attrs.CommandType) {
			s.entityError(w, "ATTRIBUTE.INVALID", fmt.Sprintf("The commandParam member '%s' does not apply to '%s'", key, attrs.CommandType))
			return
		}
	}
	if attrs.CommandType == "ENABLE_LOST_MODE" && attrs.CommandParam["message"] == nil && attrs.CommandParam["phoneNumber"] == nil {
		s.entityError(w, "ATTRIBUTE.REQUIRED", "ENABLE_LOST_MODE requires 'message', 'phoneNumber', or both")
		return
	}

	e := &commandExecution{id: randomHex(16), created: now(), request: &CommandExecutionRequest{CommandType: attrs.CommandType, Channel: attrs.Channel, Params: maps.Clone(attrs.CommandParam)}}
	e.CommandType, e.Channel = attrs.CommandType, attrs.Channel
	e.request.ID = e.id
	for _, target := range attrs.Targets {
		e.request.SerialNumbers = append(e.request.SerialNumbers, target.SerialNumber)
		if _, managed := s.mdmDevices[target.SerialNumber]; !managed {
			e.rejected++
			continue
		}
		e.accepted++
		e.Devices = append(e.Devices, CommandDevice{Serial: target.SerialNumber, Status: "Pending"})
		outcome, ok := s.commandOutcomes[target.SerialNumber]
		if !ok {
			outcome = commandOutcome{status: "Acknowledged"}
		}
		final := CommandDevice{Serial: target.SerialNumber, Status: outcome.status, Errors: slices.Clone(outcome.errors)}
		if outcome.status != "Pending" {
			final.RespondedAt = now()
		}
		e.final = append(e.final, final)
	}
	s.commandExecutions[e.id] = e
	s.commandExecutionOrder = append(s.commandExecutionOrder, e.id)

	created := map[string]any{"commandType": e.CommandType, "channel": e.Channel, "devicesAccepted": e.accepted, "devicesRejected": e.rejected}
	if s.commandCountsOmitted {
		delete(created, "devicesAccepted")
		delete(created, "devicesRejected")
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"data": map[string]any{
			"type":       "mdmCommandExecutions",
			"id":         e.id,
			"attributes": created,
			"links":      map[string]any{"self": s.URL + "/v1/mdmCommandExecutions/" + e.id},
		},
		"links": map[string]any{"self": s.URL + "/v1/mdmCommandExecutions/" + e.id},
	})
}

// getMdmCommandExecution reports a created execution's devices as Pending on the first poll and as their outcomes from the second on.
func (s *Server) getMdmCommandExecution(w http.ResponseWriter, r *http.Request) {
	e, ok := s.commandExecutions[r.PathValue("id")]
	if !ok {
		s.notFound(w, "mdmCommandExecutions", r.PathValue("id"))
		return
	}
	if e.final != nil {
		e.polls++
		if e.polls >= 2 {
			e.Devices, e.final = e.final, nil
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data":  s.commandExecutionResource(e),
		"links": map[string]any{"self": s.URL + r.URL.Path},
	})
}
