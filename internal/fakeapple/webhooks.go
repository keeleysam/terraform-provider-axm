// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package fakeapple

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
)

// webhookEventTypes are the event types Apple documents for webhooks.
var webhookEventTypes = []string{
	"ORG_DEVICE_ATTRIBUTE_CHANGED",
	"ORG_DEVICE_ATTRIBUTE_MIGRATION_DETAILS_CHANGED",
	"ORG_DEVICE_RELATIONSHIP_ASSIGNED_SERVER_CHANGED",
	"ORG_DEVICE_RELATIONSHIP_WARRANTY_CHANGED",
}

// WebhookState is the fake's view of a webhook, for test assertions. Secret is the last secret sent, which the API never returns; SecretUpdates counts PATCH requests that carried one.
type WebhookState struct {
	Name          string
	Enabled       bool
	EventTypes    []string
	URL           string
	Secret        string
	SecretUpdates int
	Deleted       bool
}

type webhook struct {
	id      string
	created string
	updated string
	WebhookState
}

type webhookAttributes struct {
	Name       *string   `json:"name"`
	Enabled    *bool     `json:"enabled"`
	EventTypes *[]string `json:"eventTypes"`
	Secret     *string   `json:"secret"`
	URL        *string   `json:"url"`
}

type webhookRequest struct {
	Data struct {
		Type       string            `json:"type"`
		ID         string            `json:"id"`
		Attributes webhookAttributes `json:"attributes"`
	} `json:"data"`
}

func (s *Server) webhookRoutes() []route {
	return []route{
		{pattern: "GET /v1/webhooks", handler: s.listWebhooks},
		{pattern: "POST /v1/webhooks", handler: s.createWebhook},
		{pattern: "GET /v1/webhooks/{id}", handler: s.getWebhook},
		{pattern: "PATCH /v1/webhooks/{id}", handler: s.updateWebhook},
		{pattern: "DELETE /v1/webhooks/{id}", handler: s.deleteWebhook},
	}
}

// AddWebhook creates an enabled webhook as if it had been made outside Terraform, with a random secret, and returns its ID.
func (s *Server) AddWebhook(name, url string, eventTypes ...string) string {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range eventTypes {
		if !slices.Contains(webhookEventTypes, e) {
			s.t.Fatalf("fakeapple: unknown webhook event type %q", e)
		}
	}
	return s.newWebhook(WebhookState{Name: name, Enabled: true, EventTypes: eventTypes, URL: url, Secret: randomHex(16)}).id
}

// SetWebhookEnabled turns a webhook on or off as if done in the portal, outside Terraform.
func (s *Server) SetWebhookEnabled(id string, enabled bool) {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	h, ok := s.webhooks[id]
	if !ok {
		s.t.Fatalf("fakeapple: no webhook %q", id)
	}
	h.Enabled = enabled
	h.updated = now()
}

// Webhook returns the state of the webhook with the given ID, including webhooks deleted through the API.
func (s *Server) Webhook(id string) WebhookState {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	h, ok := s.webhooks[id]
	if !ok {
		s.t.Fatalf("fakeapple: no webhook %q", id)
	}
	st := h.WebhookState
	st.EventTypes = slices.Clone(st.EventTypes)
	return st
}

func (s *Server) newWebhook(st WebhookState) *webhook {
	ts := now()
	st.EventTypes = slices.Clone(st.EventTypes)
	h := &webhook{id: newUUID(), created: ts, updated: ts, WebhookState: st}
	s.webhooks[h.id] = h
	s.webhookOrder = append(s.webhookOrder, h.id)
	return h
}

func (s *Server) liveWebhook(id string) *webhook {
	h, ok := s.webhooks[id]
	if !ok || h.Deleted {
		return nil
	}
	return h
}

// webhookResource renders a webhook. Event types come back sorted rather than in the order they were sent, so tests catch a provider that compares them as a list. The secret is never rendered.
func (s *Server) webhookResource(h *webhook) map[string]any {
	eventTypes := slices.Clone(h.EventTypes)
	slices.Sort(eventTypes)
	return map[string]any{
		"type": "webhooks",
		"id":   h.id,
		"attributes": map[string]any{
			"name":            h.Name,
			"enabled":         h.Enabled,
			"eventTypes":      eventTypes,
			"url":             h.URL,
			"createdDateTime": h.created,
			"updatedDateTime": h.updated,
		},
		"links": map[string]any{"self": s.URL + "/v1/webhooks/" + h.id},
	}
}

func (s *Server) writeWebhook(w http.ResponseWriter, status int, h *webhook, self string) {
	writeJSON(w, status, map[string]any{"data": s.webhookResource(h), "links": map[string]any{"self": self}})
}

func (s *Server) listWebhooks(w http.ResponseWriter, r *http.Request) {
	if s.unknownFilter(w, r) {
		return
	}
	var live []*webhook
	for _, id := range s.webhookOrder {
		if h := s.liveWebhook(id); h != nil {
			live = append(live, h)
		}
	}
	start, end, meta, links, ok := s.paginate(w, r, len(live))
	if !ok {
		return
	}
	data := []any{}
	for _, h := range live[start:end] {
		data = append(data, s.webhookResource(h))
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": data, "links": links, "meta": meta})
}

func (s *Server) getWebhook(w http.ResponseWriter, r *http.Request) {
	h := s.liveWebhook(r.PathValue("id"))
	if h == nil {
		s.notFound(w, "webhooks", r.PathValue("id"))
		return
	}
	s.writeWebhook(w, http.StatusOK, h, s.URL+r.URL.Path)
}

// validWebhookAttributes checks the attributes present in a. It writes an entity error and returns false on the first invalid one.
func (s *Server) validWebhookAttributes(w http.ResponseWriter, a webhookAttributes) bool {
	switch {
	case a.Name != nil && *a.Name == "":
		s.entityError(w, "ATTRIBUTE.INVALID", "The attribute 'name' must not be empty")
	case a.Secret != nil && *a.Secret == "":
		s.entityError(w, "ATTRIBUTE.INVALID", "The attribute 'secret' must not be empty")
	case a.URL != nil && !strings.HasPrefix(*a.URL, "https://"):
		s.entityError(w, "ATTRIBUTE.INVALID", "The attribute 'url' must be an HTTPS URL")
	case a.EventTypes != nil && len(*a.EventTypes) == 0:
		s.entityError(w, "ATTRIBUTE.INVALID", "The attribute 'eventTypes' must have at least one member")
	default:
		if a.EventTypes != nil {
			for _, e := range *a.EventTypes {
				if !slices.Contains(webhookEventTypes, e) {
					s.entityError(w, "ATTRIBUTE.INVALID", fmt.Sprintf("'%s' is not a valid value for 'eventTypes'", e))
					return false
				}
			}
		}
		return true
	}
	return false
}

func (s *Server) createWebhook(w http.ResponseWriter, r *http.Request) {
	var req webhookRequest
	if !s.decodeBody(w, r, &req) {
		return
	}
	a := req.Data.Attributes
	switch {
	case req.Data.Type != "webhooks":
		s.entityError(w, "INCORRECT_TYPE", fmt.Sprintf("'%s' is not the expected type 'webhooks'", req.Data.Type))
		return
	case a.Name == nil:
		s.entityError(w, "ATTRIBUTE.REQUIRED", "The attribute 'name' is required")
		return
	case a.EventTypes == nil:
		s.entityError(w, "ATTRIBUTE.REQUIRED", "The attribute 'eventTypes' is required")
		return
	case a.Secret == nil:
		s.entityError(w, "ATTRIBUTE.REQUIRED", "The attribute 'secret' is required")
		return
	case a.URL == nil:
		s.entityError(w, "ATTRIBUTE.REQUIRED", "The attribute 'url' is required")
		return
	}
	if !s.validWebhookAttributes(w, a) {
		return
	}
	enabled := true
	if a.Enabled != nil {
		enabled = *a.Enabled
	}
	h := s.newWebhook(WebhookState{Name: *a.Name, Enabled: enabled, EventTypes: *a.EventTypes, URL: *a.URL, Secret: *a.Secret})
	s.writeWebhook(w, http.StatusCreated, h, s.URL+"/v1/webhooks")
}

func (s *Server) updateWebhook(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	h := s.liveWebhook(id)
	if h == nil {
		s.notFound(w, "webhooks", id)
		return
	}
	var req webhookRequest
	if !s.decodeBody(w, r, &req) {
		return
	}
	a := req.Data.Attributes
	switch {
	case req.Data.Type != "webhooks":
		s.entityError(w, "INCORRECT_TYPE", fmt.Sprintf("'%s' is not the expected type 'webhooks'", req.Data.Type))
		return
	case req.Data.ID != id:
		s.entityError(w, "ID.INVALID", fmt.Sprintf("The id '%s' in the request body does not match the id '%s' in the URL", req.Data.ID, id))
		return
	}
	if !s.validWebhookAttributes(w, a) {
		return
	}
	if a.Name != nil {
		h.Name = *a.Name
	}
	if a.Enabled != nil {
		h.Enabled = *a.Enabled
	}
	if a.EventTypes != nil {
		h.EventTypes = slices.Clone(*a.EventTypes)
	}
	if a.URL != nil {
		h.URL = *a.URL
	}
	if a.Secret != nil {
		h.Secret = *a.Secret
		h.SecretUpdates++
	}
	h.updated = now()
	s.writeWebhook(w, http.StatusOK, h, s.URL+r.URL.Path)
}

func (s *Server) deleteWebhook(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	h := s.liveWebhook(id)
	if h == nil {
		s.notFound(w, "webhooks", id)
		return
	}
	h.Deleted = true
	w.WriteHeader(http.StatusNoContent)
}
