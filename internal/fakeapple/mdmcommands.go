// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package fakeapple

import (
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

type commandExecution struct {
	id      string
	created string
	CommandExecutionSeed
}

func (s *Server) mdmCommandRoutes() []route {
	return []route{
		{pattern: "GET /v1/mdmCommandExecutions/{id}", handler: s.getMdmCommandExecution},
	}
}

// AddMdmCommandExecution stores a command execution and returns its ID. The fake does not run commands: Task 18's create endpoint will build on the same state.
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

func (s *Server) getMdmCommandExecution(w http.ResponseWriter, r *http.Request) {
	e, ok := s.commandExecutions[r.PathValue("id")]
	if !ok {
		s.notFound(w, "mdmCommandExecutions", r.PathValue("id"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"data":  s.commandExecutionResource(e),
		"links": map[string]any{"self": s.URL + r.URL.Path},
	})
}
