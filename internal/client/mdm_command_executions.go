// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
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

// MaxMdmCommandTargets is the most serial numbers Apple accepts in one command execution.
const MaxMdmCommandTargets = 100

// Per-device command statuses Apple reports in perDeviceStatus.
const (
	MdmCommandStatusPending      = "Pending"
	MdmCommandStatusAcknowledged = "Acknowledged"
	MdmCommandStatusError        = "Error"
)

/*
MdmCommandExecutionRequest is a device management command to send. Channel is Apple's `channel` attribute ("DEVICE" is the only value Apple documents). Params holds the command's commandParam members under Apple's JSON names (for example "message" or "newPassword"); a nil or empty map sends no commandParam.

Params can carry passwords. They are sent to Apple and nowhere else: the debug log redacts keys containing "password" and the client never puts request bodies in errors.
*/
type MdmCommandExecutionRequest struct {
	CommandType   MdmCommandType
	Channel       string
	SerialNumbers []string
	Params        map[string]any
}

type mdmCommandExecutionCreateRequest struct {
	Data mdmCommandExecutionCreateRequestData `json:"data"`
}

type mdmCommandExecutionCreateRequestData struct {
	Type       string                                     `json:"type"`
	Attributes mdmCommandExecutionCreateRequestAttributes `json:"attributes"`
}

type mdmCommandExecutionCreateRequestAttributes struct {
	CommandType  MdmCommandType     `json:"commandType"`
	Channel      string             `json:"channel"`
	Targets      []mdmCommandTarget `json:"targets"`
	CommandParam map[string]any     `json:"commandParam,omitempty"`
}

type mdmCommandTarget struct {
	SerialNumber string `json:"serialNumber"`
}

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

// CreateMdmCommandExecution sends a device management command to between 1 and MaxMdmCommandTargets devices and returns the new execution, whose attributes carry only devicesAccepted and devicesRejected. Use WaitForMdmCommandExecution to follow the devices' responses.
func (c *Client) CreateMdmCommandExecution(ctx context.Context, req MdmCommandExecutionRequest) (*MdmCommandExecution, error) {
	if len(req.SerialNumbers) == 0 || len(req.SerialNumbers) > MaxMdmCommandTargets {
		return nil, fmt.Errorf("a command execution targets between 1 and %d serial numbers, got %d", MaxMdmCommandTargets, len(req.SerialNumbers))
	}
	targets := make([]mdmCommandTarget, len(req.SerialNumbers))
	for i, serial := range req.SerialNumbers {
		targets[i] = mdmCommandTarget{SerialNumber: serial}
	}
	request := mdmCommandExecutionCreateRequest{Data: mdmCommandExecutionCreateRequestData{
		Type: "mdmCommandExecutions",
		Attributes: mdmCommandExecutionCreateRequestAttributes{
			CommandType:  req.CommandType,
			Channel:      req.Channel,
			Targets:      targets,
			CommandParam: req.Params,
		},
	}}
	var response MdmCommandExecutionResponse
	if err := c.postJSON(ctx, "/v1/mdmCommandExecutions", request, &response); err != nil {
		return nil, err
	}
	return &response.Data, nil
}

// mdmErrorChainLimit is how many entries of one device's error chain MdmCommandError.Error shows before it only counts the rest. Every failed device is always named.
const mdmErrorChainLimit = 3

// MdmCommandError is returned by WaitForMdmCommandExecution when the execution reports an error of its own or devices that answered with an error. Failed lists those devices with Apple's error chains.
type MdmCommandError struct {
	ExecutionID    string
	CommandType    MdmCommandType
	ExecutionError string
	Failed         []MdmPerDeviceStatus
}

// Error names the execution and lists every failed device's serial number with its error chain, showing at most mdmErrorChainLimit entries of each chain.
func (e *MdmCommandError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "command execution %s (%s) failed", e.ExecutionID, e.CommandType)
	if e.ExecutionError != "" {
		fmt.Fprintf(&b, ": %s", e.ExecutionError)
	}
	if len(e.Failed) > 0 {
		fmt.Fprintf(&b, "\n\n%d device(s) reported an error:", len(e.Failed))
	}
	for _, d := range e.Failed {
		chain := d.ErrorChain
		more := ""
		if len(chain) > mdmErrorChainLimit {
			more = fmt.Sprintf("; and %d more errors", len(chain)-mdmErrorChainLimit)
			chain = chain[:mdmErrorChainLimit]
		}
		fmt.Fprintf(&b, "\n- %s: %s%s", d.SerialNumber, FormatMdmErrorChain(chain), more)
	}
	return b.String()
}

// FormatMdmErrorChain renders a device's error chain as "description (domain code)" entries joined by "; ".
func FormatMdmErrorChain(chain []MdmErrorChainItem) string {
	if len(chain) == 0 {
		return "Apple reported no error details"
	}
	parts := make([]string, len(chain))
	for i, item := range chain {
		parts[i] = fmt.Sprintf("%s (%s %d)", item.LocalizedDescription, item.ErrorDomain, item.ErrorCode)
	}
	return strings.Join(parts, "; ")
}

// finished reports whether every device Apple lists has answered (Acknowledged or Error) and none is counted as pending, or whether the execution failed as a whole before listing any device.
func (a MdmCommandExecutionAttributes) finished() bool {
	if len(a.PerDeviceStatus) == 0 {
		return a.Error != ""
	}
	if a.StatusSummary != nil && a.StatusSummary.Pending > 0 {
		return false
	}
	for _, d := range a.PerDeviceStatus {
		if d.Status != MdmCommandStatusAcknowledged && d.Status != MdmCommandStatusError {
			return false
		}
	}
	return true
}

/*
WaitForMdmCommandExecution polls a command execution every pollInterval until every device in perDeviceStatus has answered with Acknowledged or Error, and returns it.

When the execution reports an error of its own, or any device answered with Error, the execution is returned together with an *MdmCommandError naming those devices. A device that has not checked in stays Pending, so there is no attempt limit: polling stops only when ctx is done, and then the last execution seen is returned with the context's error wrapped, so the caller can name the devices still pending.
*/
func (c *Client) WaitForMdmCommandExecution(ctx context.Context, id string, pollInterval time.Duration) (*MdmCommandExecution, error) {
	var last *MdmCommandExecution
	for {
		if err := waitWithContext(ctx, pollInterval); err != nil {
			return last, fmt.Errorf("waiting for command execution %s: %w", id, err)
		}

		execution, err := c.GetMdmCommandExecution(ctx, id)
		if err != nil {
			if ctx.Err() != nil {
				return last, fmt.Errorf("waiting for command execution %s: %w", id, ctx.Err())
			}
			return last, fmt.Errorf("checking command execution %s: %w", id, err)
		}
		last = execution

		attrs := execution.Attributes
		if !attrs.finished() {
			continue
		}
		cmdErr := &MdmCommandError{ExecutionID: id, CommandType: attrs.CommandType, ExecutionError: attrs.Error}
		for _, d := range attrs.PerDeviceStatus {
			if d.Status == MdmCommandStatusError {
				cmdErr.Failed = append(cmdErr.Failed, d)
			}
		}
		if cmdErr.ExecutionError != "" || len(cmdErr.Failed) > 0 {
			return execution, cmdErr
		}
		return execution, nil
	}
}
