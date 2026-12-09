// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

// executionJSON is the example from Apple's "Get Device Management Command Execution Status" page.
const executionJSON = `{
  "data": {
    "type": "mdmCommandExecutions",
    "id": "A3C7E49F18DB4B2FA6D8E91C53720BDE",
    "attributes": {
      "commandType": "DEVICE_LOCK",
      "channel": "DEVICE",
      "createdDateTime": "2026-09-15T14:30:00Z",
      "statusSummary": {"total": 2, "pending": 0, "acknowledged": 1, "error": 1},
      "perDeviceStatus": [
        {"serialNumber": "DNQG1234ABCD", "status": "Acknowledged", "respondedAtDateTime": "2026-09-15T14:31:12Z"},
        {"serialNumber": "FVFX5678EFGH", "status": "Error", "respondedAtDateTime": "2026-09-15T14:31:45Z",
         "errorChain": [{"localizedDescription": "The device is not supervised.", "errorCode": 12064, "errorDomain": "MCMDMErrorDomain"}]}
      ]
    },
    "links": {"self": "https://api-business.apple.com/v1/mdmCommandExecutions/A3C7E49F18DB4B2FA6D8E91C53720BDE"}
  },
  "links": {"self": "https://api-business.apple.com/v1/mdmCommandExecutions/A3C7E49F18DB4B2FA6D8E91C53720BDE"}
}`

func TestGetMdmCommandExecution(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/mdmCommandExecutions/A3C7E49F18DB4B2FA6D8E91C53720BDE" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(executionJSON))
	}))
	defer server.Close()

	got, err := newTestClient(t, server).GetMdmCommandExecution(context.Background(), "A3C7E49F18DB4B2FA6D8E91C53720BDE")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	a := got.Attributes
	if got.ID != "A3C7E49F18DB4B2FA6D8E91C53720BDE" || a.CommandType != MdmCommandDeviceLock || a.Channel != "DEVICE" || a.CreatedDateTime != "2026-09-15T14:30:00Z" {
		t.Fatalf("unexpected execution: %#v", got)
	}
	if a.StatusSummary == nil || a.StatusSummary.Total != 2 || a.StatusSummary.Acknowledged != 1 || a.StatusSummary.Error != 1 || a.StatusSummary.Pending != 0 {
		t.Fatalf("unexpected status summary: %#v", a.StatusSummary)
	}
	if a.DevicesAccepted != nil || a.DevicesRejected != nil {
		t.Errorf("devicesAccepted and devicesRejected are only in the create response, got %v and %v", a.DevicesAccepted, a.DevicesRejected)
	}
	if len(a.PerDeviceStatus) != 2 {
		t.Fatalf("expected two per-device statuses, got %#v", a.PerDeviceStatus)
	}
	failed := a.PerDeviceStatus[1]
	if failed.SerialNumber != "FVFX5678EFGH" || failed.Status != "Error" || len(failed.ErrorChain) != 1 ||
		failed.ErrorChain[0].ErrorCode != 12064 || failed.ErrorChain[0].ErrorDomain != "MCMDMErrorDomain" ||
		failed.ErrorChain[0].LocalizedDescription != "The device is not supervised." {
		t.Fatalf("unexpected failed device: %#v", failed)
	}
}

func TestGetMdmCommandExecution_notFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"errors":[{"status":"404","code":"NOT_FOUND","title":"The specified resource does not exist","detail":"no such execution"}]}`))
	}))
	defer server.Close()

	_, err := newTestClient(t, server).GetMdmCommandExecution(context.Background(), "missing")
	if !IsNotFound(err) {
		t.Fatalf("expected a not found error, got %v", err)
	}
}

// createResponseJSON is the example from Apple's "Execute a Device Management Command" page.
const createResponseJSON = `{
  "data": {
    "type": "mdmCommandExecutions",
    "id": "A3C7E49F18DB4B2FA6D8E91C53720BDE",
    "attributes": {"commandType": "DEVICE_LOCK", "channel": "DEVICE", "devicesAccepted": 2, "devicesRejected": 0},
    "links": {"self": "https://api-business.apple.com/v1/mdmCommandExecutions/A3C7E49F18DB4B2FA6D8E91C53720BDE"}
  },
  "links": {"self": "https://api-business.apple.com/v1/mdmCommandExecutions/A3C7E49F18DB4B2FA6D8E91C53720BDE"}
}`

func TestCreateMdmCommandExecution(t *testing.T) {
	var body []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/mdmCommandExecutions" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		body, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(createResponseJSON))
	}))
	defer server.Close()

	got, err := newTestClient(t, server).CreateMdmCommandExecution(context.Background(), MdmCommandExecutionRequest{
		CommandType:   MdmCommandDeviceLock,
		Channel:       "DEVICE",
		SerialNumbers: []string{"DNQG1234ABCD", "FVFX5678EFGH"},
		Params:        map[string]any{"message": "This device has been locked by your administrator.", "phoneNumber": "1-800-555-0199"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.ID != "A3C7E49F18DB4B2FA6D8E91C53720BDE" || got.Attributes.DevicesAccepted == nil || *got.Attributes.DevicesAccepted != 2 || got.Attributes.DevicesRejected == nil || *got.Attributes.DevicesRejected != 0 {
		t.Fatalf("unexpected execution: %#v", got)
	}

	// The request body of the example on Apple's "Execute a Device Management Command" page.
	var gotBody, wantBody any
	if err := json.Unmarshal(body, &gotBody); err != nil {
		t.Fatalf("request body is not JSON: %v", err)
	}
	_ = json.Unmarshal([]byte(`{"data":{"type":"mdmCommandExecutions","attributes":{"commandType":"DEVICE_LOCK","channel":"DEVICE","targets":[{"serialNumber":"DNQG1234ABCD"},{"serialNumber":"FVFX5678EFGH"}],"commandParam":{"message":"This device has been locked by your administrator.","phoneNumber":"1-800-555-0199"}}}}`), &wantBody)
	if !reflect.DeepEqual(gotBody, wantBody) {
		t.Errorf("unexpected request body:\n got %s", body)
	}
}

func TestCreateMdmCommandExecution_noParams(t *testing.T) {
	var body []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(createResponseJSON))
	}))
	defer server.Close()

	if _, err := newTestClient(t, server).CreateMdmCommandExecution(context.Background(), MdmCommandExecutionRequest{CommandType: MdmCommandClearPasscode, Channel: "DEVICE", SerialNumbers: []string{"DNQG1234ABCD"}}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if strings.Contains(string(body), "commandParam") {
		t.Errorf("a command without parameters must not send commandParam: %s", body)
	}
}

func TestCreateMdmCommandExecution_targetLimits(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("no request expected, got %s %s", r.Method, r.URL.Path)
	}))
	defer server.Close()
	c := newTestClient(t, server)

	serials := make([]string, MaxMdmCommandTargets+1)
	for i := range serials {
		serials[i] = fmt.Sprintf("SERIAL%04d", i)
	}
	for _, tc := range []struct {
		name    string
		serials []string
	}{{"none", nil}, {"over the limit", serials}} {
		if _, err := c.CreateMdmCommandExecution(context.Background(), MdmCommandExecutionRequest{CommandType: MdmCommandPlayLostModeSound, Channel: "DEVICE", SerialNumbers: tc.serials}); err == nil {
			t.Errorf("%s: expected an error", tc.name)
		}
	}
}

// pollingServer answers GET /v1/mdmCommandExecutions/{id} with each of responses in turn, repeating the last one.
func pollingServer(t *testing.T, responses ...string) (*httptest.Server, func() int) {
	t.Helper()
	var mu sync.Mutex
	gets := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Method != http.MethodGet || r.URL.Path != "/v1/mdmCommandExecutions/EXEC1" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		i := min(gets, len(responses)-1)
		gets++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(responses[i]))
	}))
	t.Cleanup(server.Close)
	return server, func() int { mu.Lock(); defer mu.Unlock(); return gets }
}

func executionWith(devices string) string {
	return `{"data":{"type":"mdmCommandExecutions","id":"EXEC1","attributes":{"commandType":"ENABLE_LOST_MODE","channel":"DEVICE","createdDateTime":"2026-12-09T10:00:00Z","perDeviceStatus":[` + devices + `]}},"links":{"self":"x"}}`
}

func TestWaitForMdmCommandExecution(t *testing.T) {
	server, gets := pollingServer(t,
		executionWith(`{"serialNumber":"A1","status":"Pending"},{"serialNumber":"B2","status":"Pending"}`),
		executionWith(`{"serialNumber":"A1","status":"Acknowledged"},{"serialNumber":"B2","status":"Pending"}`),
		executionWith(`{"serialNumber":"A1","status":"Acknowledged"},{"serialNumber":"B2","status":"Acknowledged"}`),
	)

	got, err := newTestClient(t, server).WaitForMdmCommandExecution(context.Background(), "EXEC1", time.Millisecond)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gets() != 3 {
		t.Errorf("expected three polls, got %d", gets())
	}
	if len(got.Attributes.PerDeviceStatus) != 2 || got.Attributes.PerDeviceStatus[1].Status != "Acknowledged" {
		t.Errorf("unexpected execution: %#v", got.Attributes)
	}
}

func TestWaitForMdmCommandExecution_deviceError(t *testing.T) {
	server, _ := pollingServer(t,
		executionWith(`{"serialNumber":"A1","status":"Pending"},{"serialNumber":"B2","status":"Pending"}`),
		executionWith(`{"serialNumber":"A1","status":"Acknowledged"},{"serialNumber":"B2","status":"Error","errorChain":[{"localizedDescription":"The device is not supervised.","errorCode":12064,"errorDomain":"MCMDMErrorDomain"},{"localizedDescription":"Lost Mode is not available.","errorCode":12078,"errorDomain":"MCMDMErrorDomain"}]}`),
	)

	got, err := newTestClient(t, server).WaitForMdmCommandExecution(context.Background(), "EXEC1", time.Millisecond)
	var cmdErr *MdmCommandError
	if !errors.As(err, &cmdErr) {
		t.Fatalf("expected an *MdmCommandError, got %v", err)
	}
	if got == nil || cmdErr.ExecutionID != "EXEC1" || len(cmdErr.Failed) != 1 || cmdErr.Failed[0].SerialNumber != "B2" {
		t.Fatalf("unexpected result: %#v, %#v", got, cmdErr)
	}
	for _, want := range []string{"EXEC1", "B2", "The device is not supervised. (MCMDMErrorDomain 12064)", "Lost Mode is not available. (MCMDMErrorDomain 12078)"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("expected %q in the error, got %q", want, err.Error())
		}
	}
	if strings.Contains(err.Error(), "A1") {
		t.Errorf("the acknowledged device should not be named in the error: %q", err.Error())
	}
}

func TestWaitForMdmCommandExecution_executionError(t *testing.T) {
	server, _ := pollingServer(t, `{"data":{"type":"mdmCommandExecutions","id":"EXEC1","attributes":{"commandType":"DEVICE_LOCK","channel":"DEVICE","error":"The command could not be sent."}},"links":{"self":"x"}}`)

	_, err := newTestClient(t, server).WaitForMdmCommandExecution(context.Background(), "EXEC1", time.Millisecond)
	var cmdErr *MdmCommandError
	if !errors.As(err, &cmdErr) || !strings.Contains(err.Error(), "The command could not be sent.") {
		t.Fatalf("expected an *MdmCommandError with Apple's error, got %v", err)
	}
}

func TestWaitForMdmCommandExecution_contextDone(t *testing.T) {
	server, _ := pollingServer(t, executionWith(`{"serialNumber":"A1","status":"Acknowledged"},{"serialNumber":"B2","status":"Pending"}`))

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	got, err := newTestClient(t, server).WaitForMdmCommandExecution(ctx, "EXEC1", time.Millisecond)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected the context's error, got %v", err)
	}
	if got == nil || len(got.Attributes.PerDeviceStatus) != 2 {
		t.Fatalf("expected the last execution seen so callers can name the pending devices, got %#v", got)
	}
}

// TestMdmCommandErrorNamesEveryDevice checks that the error names every failed serial number, however many, shortening long error chains instead of the device list.
func TestMdmCommandErrorNamesEveryDevice(t *testing.T) {
	chain := make([]MdmErrorChainItem, 6)
	for i := range chain {
		chain[i] = MdmErrorChainItem{LocalizedDescription: fmt.Sprintf("problem %d", i), ErrorCode: int64(12000 + i), ErrorDomain: "MCMDMErrorDomain"}
	}
	e := &MdmCommandError{ExecutionID: "EXEC1", CommandType: MdmCommandEraseDevice}
	for i := range MaxMdmCommandTargets {
		e.Failed = append(e.Failed, MdmPerDeviceStatus{SerialNumber: fmt.Sprintf("SERIAL%04d", i), Status: MdmCommandStatusError, ErrorChain: chain})
	}

	msg := e.Error()
	for _, d := range e.Failed {
		if !strings.Contains(msg, "- "+d.SerialNumber+": problem 0 (MCMDMErrorDomain 12000)") {
			t.Fatalf("expected %s with its first error in the message", d.SerialNumber)
		}
	}
	if strings.Contains(msg, "problem 5") {
		t.Errorf("expected long error chains to be shortened")
	}
	if !strings.Contains(msg, "and 3 more errors") {
		t.Errorf("expected the shortened chain to say how many errors were left out: %s", msg[:300])
	}
}
