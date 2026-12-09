// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package fakeapple

import (
	"fmt"
	"net/http"
	"slices"
	"time"
)

// RedeliveryOutcome is how the fake reports the deliveries that redelivery requests create. DeliveryState is SUCCEEDED, FAILED or PENDING; empty ErrorMessage and ResponseBody and a zero HTTPStatusCode are rendered as null.
type RedeliveryOutcome struct {
	DeliveryState  string
	HTTPStatusCode int
	ErrorMessage   string
	ResponseBody   string
}

type toOneLinkage struct {
	Data struct {
		Type string `json:"type"`
		ID   string `json:"id"`
	} `json:"data"`
}

type webhookPingRequest struct {
	Data struct {
		Type          string `json:"type"`
		Relationships struct {
			Webhook *toOneLinkage `json:"webhook"`
		} `json:"relationships"`
	} `json:"data"`
}

type webhookDeliveryRequest struct {
	Data struct {
		Type          string `json:"type"`
		Relationships struct {
			Template *toOneLinkage `json:"template"`
		} `json:"relationships"`
	} `json:"data"`
}

func (s *Server) webhookActionRoutes() []route {
	return []route{
		{pattern: "POST /v1/webhookPings", handler: s.createWebhookPing},
		{pattern: "POST /v1/webhookDeliveries", handler: s.createWebhookRedelivery},
	}
}

// WebhookPings returns how many pings have been requested for a webhook.
func (s *Server) WebhookPings(webhookID string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.webhookPings[webhookID]
}

// Redeliveries returns the IDs of the deliveries that redelivery requests named as their template, in request order.
func (s *Server) Redeliveries() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.redeliveries)
}

// SetRedeliveryOutcome sets how later redeliveries turn out. The default is SUCCEEDED with HTTP 200 and body OK.
func (s *Server) SetRedeliveryOutcome(o RedeliveryOutcome) {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if !slices.Contains(webhookDeliveryStates, o.DeliveryState) {
		s.t.Fatalf("fakeapple: unknown delivery state %q", o.DeliveryState)
	}
	s.redeliveryOutcome = o
}

// relationshipTarget checks a required to-one relationship and returns its ID, writing Apple's entity error and returning false when it is missing or of the wrong type.
func (s *Server) relationshipTarget(w http.ResponseWriter, name, wantType string, l *toOneLinkage) (string, bool) {
	switch {
	case l == nil || l.Data.ID == "":
		s.entityError(w, "RELATIONSHIP.REQUIRED", fmt.Sprintf("The relationship '%s' is required", name))
		return "", false
	case l.Data.Type != wantType:
		s.entityError(w, "RELATIONSHIP.INVALID", fmt.Sprintf("'%s' is not the expected type '%s' for the relationship '%s'", l.Data.Type, wantType, name))
		return "", false
	}
	return l.Data.ID, true
}

/*
createWebhookPing implements Apple's "Create a Webhook Ping". The fake records the ping and answers with the documented 201 body (type and ID only); it sends nothing to the webhook's URL.

Apple documents no 404 for this endpoint, so a webhook that does not exist is refused the way the fake refuses other unknown relationship targets, with 409 ENTITY_ERROR.RELATIONSHIP.INVALID.
*/
func (s *Server) createWebhookPing(w http.ResponseWriter, r *http.Request) {
	var req webhookPingRequest
	if !s.decodeBody(w, r, &req) {
		return
	}
	if req.Data.Type != "webhookPings" {
		s.entityError(w, "INCORRECT_TYPE", fmt.Sprintf("'%s' is not the expected type 'webhookPings'", req.Data.Type))
		return
	}
	id, ok := s.relationshipTarget(w, "webhook", "webhooks", req.Data.Relationships.Webhook)
	if !ok {
		return
	}
	if s.liveWebhook(id) == nil {
		s.entityError(w, "RELATIONSHIP.INVALID", fmt.Sprintf("There is no resource of type 'webhooks' with id '%s'", id))
		return
	}
	s.webhookPings[id]++
	pingID := newUUID()
	writeJSON(w, http.StatusCreated, map[string]any{
		"data":  map[string]any{"type": "webhookPings", "id": pingID},
		"links": map[string]any{"self": s.URL + "/v1/webhookPings/" + pingID},
	})
}

// createWebhookRedelivery implements Apple's "Create a Webhook Delivery": it sends the template delivery's event again as a new delivery (redelivery true) on the same webhook, which turns out as SetRedeliveryOutcome says. An unknown template is refused like createWebhookPing refuses an unknown webhook.
func (s *Server) createWebhookRedelivery(w http.ResponseWriter, r *http.Request) {
	var req webhookDeliveryRequest
	if !s.decodeBody(w, r, &req) {
		return
	}
	if req.Data.Type != "webhookDeliveries" {
		s.entityError(w, "INCORRECT_TYPE", fmt.Sprintf("'%s' is not the expected type 'webhookDeliveries'", req.Data.Type))
		return
	}
	id, ok := s.relationshipTarget(w, "template", "webhookDeliveries", req.Data.Relationships.Template)
	if !ok {
		return
	}
	var hook *webhook
	var template *webhookDelivery
	for webhookID, deliveries := range s.webhookDeliveries {
		for _, d := range deliveries {
			if d.id == id {
				hook, template = s.liveWebhook(webhookID), d
			}
		}
	}
	if hook == nil || template == nil {
		s.entityError(w, "RELATIONSHIP.INVALID", fmt.Sprintf("There is no resource of type 'webhookDeliveries' with id '%s'", id))
		return
	}

	o := s.redeliveryOutcome
	created := time.Now().UTC().Format(time.RFC3339)
	sent := ""
	if o.DeliveryState != "PENDING" {
		sent = created
	}
	d := &webhookDelivery{id: newUUID(), eventID: template.eventID, WebhookDeliverySeed: WebhookDeliverySeed{
		CreatedDateTime: created,
		DeliveryState:   o.DeliveryState,
		ErrorMessage:    o.ErrorMessage,
		Redelivery:      true,
		SentDateTime:    sent,
		HTTPStatusCode:  o.HTTPStatusCode,
		ResponseBody:    o.ResponseBody,
		EventType:       template.EventType,
		EventPayload:    template.EventPayload,
		IsPingEvent:     template.IsPingEvent,
	}}
	s.webhookDeliveries[hook.id] = append(s.webhookDeliveries[hook.id], d)
	s.redeliveries = append(s.redeliveries, id)
	writeJSON(w, http.StatusCreated, map[string]any{
		"data":  s.webhookDeliveryResource(hook, d),
		"links": map[string]any{"self": s.URL + "/v1/webhookDeliveries/" + d.id},
	})
}
