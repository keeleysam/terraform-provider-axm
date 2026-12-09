// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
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
