// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// OrgDeviceActivityType is the type of organization device activity to create.
type OrgDeviceActivityType string

// Organization device activity types supported by the Apple School and Business Manager APIs.
const (
	OrgDeviceActivityAssignDevices                  OrgDeviceActivityType = "ASSIGN_DEVICES"
	OrgDeviceActivityUnassignDevices                OrgDeviceActivityType = "UNASSIGN_DEVICES"
	OrgDeviceActivityAssignWithMDMMigrationDeadline OrgDeviceActivityType = "ASSIGN_DEVICES_WITH_MDM_MIGRATION_DEADLINE"
	OrgDeviceActivityUpdateMDMMigrationDeadline     OrgDeviceActivityType = "UPDATE_MDM_MIGRATION_DEADLINE"
	OrgDeviceActivityCancelMDMMigration             OrgDeviceActivityType = "CANCEL_MDM_MIGRATION"
	OrgDeviceActivityReleaseDevices                 OrgDeviceActivityType = "RELEASE_DEVICES"
)

// ActivityOption configures an organization device activity create request.
type ActivityOption func(*orgDeviceActivityOptions)

// orgDeviceActivityOptions holds the optional fields for an organization device activity create request.
type orgDeviceActivityOptions struct {
	serverID string
	deadline string
}

// WithMdmServer sets the mdmServer relationship of an organization device activity create request.
func WithMdmServer(serverID string) ActivityOption {
	return func(o *orgDeviceActivityOptions) {
		o.serverID = serverID
	}
}

// WithMigrationDeadline sets activityTypeMetadata.mdmMigrationDeadlineDateTime on an organization
// device activity create request.
func WithMigrationDeadline(deadline string) ActivityOption {
	return func(o *orgDeviceActivityOptions) {
		o.deadline = deadline
	}
}

// OrgDeviceActivity represents the data structure that represents an organization device activity resource.
type OrgDeviceActivity struct {
	Type       string                      `json:"type"`
	ID         string                      `json:"id"`
	Attributes OrgDeviceActivityAttributes `json:"attributes"`
	Links      ResourceLinks               `json:"links"`
}

// OrgDeviceActivityAttributes represents attributes that describe an organization device activity resource.
type OrgDeviceActivityAttributes struct {
	Status            string `json:"status"`
	SubStatus         string `json:"subStatus"`
	CreatedDateTime   string `json:"createdDateTime"`
	CompletedDateTime string `json:"completedDateTime,omitempty"`
	DownloadURL       string `json:"downloadUrl,omitempty"`
}

// OrgDeviceActivityResponse represents a response that contains a single organization device activity resource.
type OrgDeviceActivityResponse struct {
	Data  OrgDeviceActivity `json:"data"`
	Links DocumentLinks     `json:"links"`
}

// OrgDeviceActivityCreateRequest represents the request body you use to update the device management service for a device.
type OrgDeviceActivityCreateRequest struct {
	Data OrgDeviceActivityCreateRequestData `json:"data"`
}

// OrgDeviceActivityCreateRequestData represents the data element of the request body.
type OrgDeviceActivityCreateRequestData struct {
	Type          string                                      `json:"type"`
	Attributes    OrgDeviceActivityCreateRequestAttributes    `json:"attributes"`
	Relationships OrgDeviceActivityCreateRequestRelationships `json:"relationships"`
}

// OrgDeviceActivityCreateRequestAttributes represents attributes with values that you're changing as part of the create request.
type OrgDeviceActivityCreateRequestAttributes struct {
	ActivityType         string                     `json:"activityType"`
	ActivityTypeMetadata *OrgDeviceActivityMetadata `json:"activityTypeMetadata,omitzero"`
}

// OrgDeviceActivityMetadata represents additional metadata for an organization device activity, used by device management service migration activity types.
type OrgDeviceActivityMetadata struct {
	MdmMigrationDeadlineDateTime string `json:"mdmMigrationDeadlineDateTime,omitempty"`
}

// OrgDeviceActivityCreateRequestRelationships represents the relationships you include in the request, and those that you can operate on.
type OrgDeviceActivityCreateRequestRelationships struct {
	MdmServer *OrgDeviceActivityCreateRequestDataRelationshipsMdmServer `json:"mdmServer,omitzero"`
	Devices   OrgDeviceActivityCreateRequestDataRelationships           `json:"devices"`
}

// OrgDeviceActivityCreateRequestDataRelationshipsMdmServer represents the data that describe the relationship between the resources.
type OrgDeviceActivityCreateRequestDataRelationshipsMdmServer struct {
	Data Data `json:"data"`
}

// OrgDeviceActivityCreateRequestDataRelationships represents the relationships you include in the request, and those that you can operate on
type OrgDeviceActivityCreateRequestDataRelationships struct {
	Data []Data `json:"data"`
}

// CreateOrgDeviceActivity creates an organization device activity for the given activity type and devices.
// Activity types that assign devices to a device management service include WithMdmServer, and activity
// types that schedule or manage a device management service migration include WithMigrationDeadline.
func (c *Client) CreateOrgDeviceActivity(ctx context.Context, activityType OrgDeviceActivityType, deviceIDs []string, opts ...ActivityOption) (*OrgDeviceActivity, error) {
	var options orgDeviceActivityOptions
	for _, opt := range opts {
		opt(&options)
	}

	var metadata *OrgDeviceActivityMetadata
	if options.deadline != "" {
		metadata = &OrgDeviceActivityMetadata{MdmMigrationDeadlineDateTime: options.deadline}
	}

	return c.postOrgDeviceActivity(ctx, string(activityType), metadata, options.serverID, deviceIDs)
}

// postOrgDeviceActivity posts an organization device activity. An empty serverID omits the mdmServer relationship from the request.
func (c *Client) postOrgDeviceActivity(ctx context.Context, activityType string, metadata *OrgDeviceActivityMetadata, serverID string, deviceIDs []string) (*OrgDeviceActivity, error) {
	devices := make([]Data, len(deviceIDs))
	for i, id := range deviceIDs {
		devices[i] = Data{
			Type: "orgDevices",
			ID:   id,
		}
	}

	request := OrgDeviceActivityCreateRequest{
		Data: OrgDeviceActivityCreateRequestData{
			Type: "orgDeviceActivities",
			Attributes: OrgDeviceActivityCreateRequestAttributes{
				ActivityType:         activityType,
				ActivityTypeMetadata: metadata,
			},
			Relationships: OrgDeviceActivityCreateRequestRelationships{
				Devices: OrgDeviceActivityCreateRequestDataRelationships{
					Data: devices,
				},
			},
		},
	}

	if serverID != "" {
		request.Data.Relationships.MdmServer = &OrgDeviceActivityCreateRequestDataRelationshipsMdmServer{
			Data: Data{
				Type: "mdmServers",
				ID:   serverID,
			},
		}
	}

	jsonData, err := json.Marshal(request)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		fmt.Sprintf("%s/v1/orgDeviceActivities", c.baseURL), bytes.NewReader(jsonData))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.doRequest(ctx, req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return nil, c.handleErrorResponse(resp)
	}

	var response OrgDeviceActivityResponse
	if err := json.UnmarshalRead(resp.Body, &response); err != nil {
		return nil, fmt.Errorf("failed to decode response JSON: %w", err)
	}

	return &response.Data, nil
}

// GetOrgDeviceActivity retrieves information about a specific organization device activity.
func (c *Client) GetOrgDeviceActivity(ctx context.Context, activityID string, queryParams url.Values) (*OrgDeviceActivity, error) {
	baseURL := fmt.Sprintf("%s/v1/orgDeviceActivities/%s", c.baseURL, url.PathEscape(activityID))
	if len(queryParams) > 0 {
		baseURL += "?" + queryParams.Encode()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL, nil)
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

	var response OrgDeviceActivityResponse
	if err := json.UnmarshalRead(resp.Body, &response); err != nil {
		return nil, fmt.Errorf("failed to decode response JSON: %w", err)
	}

	return &response.Data, nil
}

// ActivityError is returned by WaitForOrgDeviceActivity when an activity ends without COMPLETED_WITH_SUCCESS, including partial failures. Log summarizes the failed devices from the activity log, or says why the log could not be read.
type ActivityError struct {
	ActivityID string
	Status     string
	SubStatus  string
	Log        string
}

// Error names the activity, its status and sub-status, followed by the log summary. The log's signed download URL is never included.
func (e *ActivityError) Error() string {
	msg := fmt.Sprintf("organization device activity %s ended with status %s, sub-status %s", e.ActivityID, e.Status, e.SubStatus)
	if e.Log != "" {
		msg += ":\n\n" + e.Log
	}
	return msg
}

/*
WaitForOrgDeviceActivity polls an organization device activity every pollInterval until it finishes, and returns it when it completes with COMPLETED_WITH_SUCCESS.

Any other outcome (COMPLETED with another sub-status such as COMPLETED_WITH_ERRORS, FAILED or STOPPED) returns an *ActivityError carrying a summary of the activity log. There is no attempt limit: polling stops only when ctx is done, and then the context's error is returned wrapped, so callers bound the wait with the operation's timeout.
*/
func (c *Client) WaitForOrgDeviceActivity(ctx context.Context, activityID string, pollInterval time.Duration) (*OrgDeviceActivity, error) {
	for {
		if err := waitWithContext(ctx, pollInterval); err != nil {
			return nil, fmt.Errorf("waiting for organization device activity %s: %w", activityID, err)
		}

		activity, err := c.GetOrgDeviceActivity(ctx, activityID, nil)
		if err != nil {
			return nil, fmt.Errorf("checking organization device activity %s: %w", activityID, err)
		}

		switch activity.Attributes.Status {
		case "IN_PROGRESS":
			continue
		case "COMPLETED":
			if activity.Attributes.SubStatus == "COMPLETED_WITH_SUCCESS" {
				return activity, nil
			}
		case "FAILED", "STOPPED":
		default:
			return nil, fmt.Errorf("organization device activity %s has unknown status %q (sub-status %q)", activityID, activity.Attributes.Status, activity.Attributes.SubStatus)
		}

		actErr := &ActivityError{
			ActivityID: activityID,
			Status:     activity.Attributes.Status,
			SubStatus:  activity.Attributes.SubStatus,
		}
		if activity.Attributes.DownloadURL == "" {
			actErr.Log = "Apple provided no activity log. Check the activity in Apple Business."
		} else if summary, err := c.downloadAndParseActivityLog(ctx, activity.Attributes.DownloadURL); err != nil {
			actErr.Log = fmt.Sprintf("The activity log could not be read (%v). Check the activity in Apple Business.", err)
		} else {
			actErr.Log = summary
		}
		return nil, actErr
	}
}

// activityLogErrorLimit is how many failed devices the activity log summary lists before it only counts the rest.
const activityLogErrorLimit = 10

/*
downloadAndParseActivityLog downloads an activity's CSV log from its pre-signed URL and summarizes the devices whose operation_status is not SUCCESS.

The URL is pre-signed, so the request goes out on the client's HTTP client without the Authorization header, rate limiting or request logging. Neither the URL nor anything derived from it appears in the returned summary or errors.
*/
func (c *Client) downloadAndParseActivityLog(ctx context.Context, downloadURL string) (string, error) {
	if downloadURL == "" {
		return "", errors.New("no download URL provided")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return "", errors.New("failed to create the activity log request")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
		return "", fmt.Errorf("failed to download activity log: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("failed to download activity log: HTTP %d", resp.StatusCode)
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read activity log: %w", err)
	}

	reader := csv.NewReader(bytes.NewReader(data))
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil {
		return "", fmt.Errorf("failed to parse activity log CSV: %w", err)
	}

	var headers []string
	var failures []map[string]string
	for _, record := range records {
		if isBlankRecord(record) {
			continue
		}
		if headers == nil {
			if strings.Contains(strings.ToLower(record[0]), "serial_number") {
				headers = record
			}
			continue
		}
		row := make(map[string]string, len(headers))
		for i, header := range headers {
			if i < len(record) {
				row[strings.TrimSpace(header)] = strings.TrimSpace(record[i])
			}
		}
		if status := row["operation_status"]; status != "" && status != "SUCCESS" {
			failures = append(failures, row)
		}
	}

	if len(failures) == 0 {
		return "The activity log lists no device errors. Check the activity in Apple Business for details.", nil
	}

	var summary strings.Builder
	fmt.Fprintf(&summary, "The activity log lists %d device error(s):\n", len(failures))
	for i, row := range failures {
		if i == activityLogErrorLimit {
			fmt.Fprintf(&summary, "  ... and %d more. Check the activity in Apple Business for the full list.\n", len(failures)-activityLogErrorLimit)
			break
		}
		fmt.Fprintf(&summary, "  - %s: %s", row["serial_number"], row["operation_status"])
		if sub := row["operation_substatus"]; sub != "" {
			fmt.Fprintf(&summary, " (%s)", sub)
		}
		summary.WriteString("\n")
	}
	return strings.TrimRight(summary.String(), "\n"), nil
}

// isBlankRecord reports whether every field of a CSV record is empty or whitespace.
func isBlankRecord(record []string) bool {
	for _, field := range record {
		if strings.TrimSpace(field) != "" {
			return false
		}
	}
	return true
}
