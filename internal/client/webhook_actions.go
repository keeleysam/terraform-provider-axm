// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"
)

// WebhookPingCreateRequest is the body of Apple's "Create a Webhook Ping" request.
type WebhookPingCreateRequest struct {
	Data WebhookPingCreateRequestData `json:"data"`
}

// WebhookPingCreateRequestData names the webhook to ping.
type WebhookPingCreateRequestData struct {
	Type          string                            `json:"type"`
	Relationships WebhookPingCreateRequestRelations `json:"relationships"`
}

// WebhookPingCreateRequestRelations holds the webhook relationship of a ping request.
type WebhookPingCreateRequestRelations struct {
	Webhook ToOneRelationship `json:"webhook"`
}

// WebhookPingResponse is Apple's response to a ping request: only the new ping's type and ID.
type WebhookPingResponse struct {
	Data  Data          `json:"data"`
	Links DocumentLinks `json:"links"`
}

// WebhookDeliveryCreateRequest is the body of Apple's "Create a Webhook Delivery" request, which sends an earlier delivery's event again.
type WebhookDeliveryCreateRequest struct {
	Data WebhookDeliveryCreateRequestData `json:"data"`
}

// WebhookDeliveryCreateRequestData names the delivery to send again.
type WebhookDeliveryCreateRequestData struct {
	Type          string                                `json:"type"`
	Relationships WebhookDeliveryCreateRequestRelations `json:"relationships"`
}

// WebhookDeliveryCreateRequestRelations holds the template relationship: the delivery whose event is sent again.
type WebhookDeliveryCreateRequestRelations struct {
	Template ToOneRelationship `json:"template"`
}

// ToOneRelationship is a to-one relationship (a single type and ID) in a request body.
type ToOneRelationship struct {
	Data Data `json:"data"`
}

// CreateWebhookPing asks Apple to send a ping event to a webhook's URL and returns the ping's ID.
func (c *Client) CreateWebhookPing(ctx context.Context, webhookID string) (string, error) {
	request := WebhookPingCreateRequest{Data: WebhookPingCreateRequestData{
		Type:          "webhookPings",
		Relationships: WebhookPingCreateRequestRelations{Webhook: ToOneRelationship{Data: Data{Type: "webhooks", ID: webhookID}}},
	}}
	var response WebhookPingResponse
	if err := c.postJSON(ctx, "/v1/webhookPings", request, &response); err != nil {
		return "", err
	}
	return response.Data.ID, nil
}

// CreateWebhookRedelivery asks Apple to send the event of an earlier delivery again and returns the new delivery, whose state may still be PENDING.
func (c *Client) CreateWebhookRedelivery(ctx context.Context, deliveryID string) (*WebhookDelivery, error) {
	request := WebhookDeliveryCreateRequest{Data: WebhookDeliveryCreateRequestData{
		Type:          "webhookDeliveries",
		Relationships: WebhookDeliveryCreateRequestRelations{Template: ToOneRelationship{Data: Data{Type: "webhookDeliveries", ID: deliveryID}}},
	}}
	var response WebhookDeliveryResponse
	if err := c.postJSON(ctx, "/v1/webhookDeliveries", request, &response); err != nil {
		return nil, err
	}
	return &response.Data, nil
}

// postJSON POSTs request as JSON to path (relative to the base URL), expects 201 Created or 200 OK, and decodes the response into response. Other statuses come back as an APIError.
func (c *Client) postJSON(ctx context.Context, path string, request, response any) error {
	jsonData, err := json.Marshal(request)
	if err != nil {
		return fmt.Errorf("failed to marshal request payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(jsonData))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.doRequest(ctx, req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return c.handleErrorResponse(resp)
	}
	if err := json.UnmarshalRead(resp.Body, response); err != nil {
		return fmt.Errorf("failed to decode response JSON: %w", err)
	}
	return nil
}
