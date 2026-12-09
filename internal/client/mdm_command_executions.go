// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/url"
)

// MdmCommandType is the type of device management command an MdmCommandExecution runs, from Apple's MdmCommandType.
type MdmCommandType string

const (
	MdmCommandDeviceLock          MdmCommandType = "DEVICE_LOCK"
	MdmCommandEraseDevice         MdmCommandType = "ERASE_DEVICE"
	MdmCommandClearPasscode       MdmCommandType = "CLEAR_PASSCODE"
	MdmCommandSetRecoveryLock     MdmCommandType = "SET_RECOVERY_LOCK"
	MdmCommandRotateFileVaultKey  MdmCommandType = "ROTATE_FILE_VAULT_KEY"
	MdmCommandSetFirmwarePassword MdmCommandType = "SET_FIRMWARE_PASSWORD"
	MdmCommandEnableLostMode      MdmCommandType = "ENABLE_LOST_MODE"
	MdmCommandDisableLostMode     MdmCommandType = "DISABLE_LOST_MODE"
	MdmCommandPlayLostModeSound   MdmCommandType = "PLAY_LOST_MODE_SOUND"
)

// MdmCommandExecutionResponse represents a response that contains a single command execution.
type MdmCommandExecutionResponse struct {
	Data  MdmCommandExecution `json:"data"`
	Links DocumentLinks       `json:"links"`
}

// MdmCommandExecution represents a device management command that was sent to one or more devices.
type MdmCommandExecution struct {
	Type       string                        `json:"type"`
	ID         string                        `json:"id"`
	Attributes MdmCommandExecutionAttributes `json:"attributes"`
	Links      ResourceLinks                 `json:"links"`
}

/*
MdmCommandExecutionAttributes describes a command execution. Apple returns two shapes of the same resource: the create response carries DevicesAccepted and DevicesRejected, the GET response carries CreatedDateTime, StatusSummary and PerDeviceStatus. Fields absent from a response keep their zero value, and the pointers are nil.
*/
type MdmCommandExecutionAttributes struct {
	CommandType     MdmCommandType           `json:"commandType"`
	Channel         string                   `json:"channel"`
	CreatedDateTime string                   `json:"createdDateTime,omitempty"`
	DevicesAccepted *int64                   `json:"devicesAccepted,omitempty"`
	DevicesRejected *int64                   `json:"devicesRejected,omitempty"`
	Error           string                   `json:"error,omitempty"`
	StatusSummary   *MdmCommandStatusSummary `json:"statusSummary,omitempty"`
	PerDeviceStatus []MdmPerDeviceStatus     `json:"perDeviceStatus,omitempty"`
}

// MdmCommandStatusSummary counts the target devices by what they reported.
type MdmCommandStatusSummary struct {
	Total        int64 `json:"total"`
	Pending      int64 `json:"pending"`
	Acknowledged int64 `json:"acknowledged"`
	Error        int64 `json:"error"`
}

// MdmPerDeviceStatus is how one target device responded to a command.
type MdmPerDeviceStatus struct {
	SerialNumber        string              `json:"serialNumber"`
	Status              string              `json:"status"`
	RespondedAtDateTime string              `json:"respondedAtDateTime,omitempty"`
	ErrorChain          []MdmErrorChainItem `json:"errorChain,omitempty"`
}

// MdmErrorChainItem is one error a device reported for a command.
type MdmErrorChainItem struct {
	LocalizedDescription string `json:"localizedDescription"`
	ErrorCode            int64  `json:"errorCode"`
	ErrorDomain          string `json:"errorDomain"`
}

// GetMdmCommandExecution retrieves the status of a previously submitted command execution.
func (c *Client) GetMdmCommandExecution(ctx context.Context, id string) (*MdmCommandExecution, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("%s/v1/mdmCommandExecutions/%s", c.baseURL, url.PathEscape(id)), nil)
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

	var response MdmCommandExecutionResponse
	if err := json.UnmarshalRead(resp.Body, &response); err != nil {
		return nil, fmt.Errorf("failed to decode response JSON: %w", err)
	}
	return &response.Data, nil
}
