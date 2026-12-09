// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package fakeapple

import (
	"fmt"
	"net/http"
	"slices"
	"time"
)

// WebhookDeliverySeed describes a delivery that already exists at Apple. CreatedDateTime must be RFC 3339. DeliveryState is SUCCEEDED, FAILED or PENDING. Empty ErrorMessage, SentDateTime, ResponseBody and a zero HTTPStatusCode are rendered as null. The event the delivery sent gets its own ID.
type WebhookDeliverySeed struct {
	CreatedDateTime string
	DeliveryState   string
	ErrorMessage    string
	Redelivery      bool
	SentDateTime    string
	HTTPStatusCode  int
	ResponseBody    string
	EventType       string
	EventPayload    string
	IsPingEvent     bool
}

type webhookDelivery struct {
	id      string
	eventID string
	WebhookDeliverySeed
}

var webhookDeliveryStates = []string{"SUCCEEDED", "FAILED", "PENDING"}

func (s *Server) webhookDeliveryRoutes() []route {
	return []route{
		{pattern: "GET /v1/webhooks/{id}/deliveries", handler: s.listWebhookDeliveries},
	}
}

// AddWebhookDelivery records a delivery for a webhook and returns its ID. Deliveries are listed in the order they were added.
func (s *Server) AddWebhookDelivery(webhookID string, seed WebhookDeliverySeed) string {
	s.t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.webhooks[webhookID]; !ok {
		s.t.Fatalf("fakeapple: no webhook %q", webhookID)
	}
	if _, err := time.Parse(time.RFC3339, seed.CreatedDateTime); err != nil {
		s.t.Fatalf("fakeapple: delivery CreatedDateTime %q is not RFC 3339", seed.CreatedDateTime)
	}
	if !slices.Contains(webhookDeliveryStates, seed.DeliveryState) {
		s.t.Fatalf("fakeapple: unknown delivery state %q", seed.DeliveryState)
	}
	d := &webhookDelivery{id: newUUID(), eventID: newUUID(), WebhookDeliverySeed: seed}
	s.webhookDeliveries[webhookID] = append(s.webhookDeliveries[webhookID], d)
	return d.id
}

func nullIfEmpty(v string) any {
	if v == "" {
		return nil
	}
	return v
}

func (s *Server) webhookDeliveryResource(h *webhook, d *webhookDelivery) map[string]any {
	var status any
	if d.HTTPStatusCode != 0 {
		status = d.HTTPStatusCode
	}
	return map[string]any{
		"type": "webhookDeliveries",
		"id":   d.id,
		"attributes": map[string]any{
			"createdDateTime": d.CreatedDateTime,
			"deliveryState":   d.DeliveryState,
			"errorMessage":    nullIfEmpty(d.ErrorMessage),
			"redelivery":      d.Redelivery,
			"sentDateTime":    nullIfEmpty(d.SentDateTime),
			"request":         map[string]any{"url": h.URL},
			"response":        map[string]any{"httpStatusCode": status, "body": nullIfEmpty(d.ResponseBody)},
		},
		"relationships": map[string]any{
			"event": map[string]any{
				"links": map[string]any{"related": s.URL + "/v1/webhookDeliveries/" + d.id + "/event"},
				"data":  map[string]any{"type": "webhookEvents", "id": d.eventID},
			},
		},
	}
}

func webhookEventResource(d *webhookDelivery) map[string]any {
	return map[string]any{
		"type": "webhookEvents",
		"id":   d.eventID,
		"attributes": map[string]any{
			"eventType":       d.EventType,
			"payload":         d.EventPayload,
			"isPingEvent":     d.IsPingEvent,
			"createdDateTime": d.CreatedDateTime,
		},
	}
}

/*
listWebhookDeliveries implements Apple's "Get All Deliveries for a Webhook". filter[deliveryState] takes one of SUCCEEDED, FAILED and PENDING. Apple documents no comma-separated list for it, so the fake treats the whole value as one state and refuses anything else. filter[createdDateTimeAtOrAfter] and filter[createdDateTimeAtBefore] take RFC 3339 timestamps and bound createdDateTime, the first inclusive and the second exclusive. include=event adds the sent events to the response as included.
*/
func (s *Server) listWebhookDeliveries(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	h := s.liveWebhook(id)
	if h == nil {
		s.notFound(w, "webhooks", id)
		return
	}
	if s.unknownFilter(w, r, "filter[deliveryState]", "filter[createdDateTimeAtOrAfter]", "filter[createdDateTimeAtBefore]") {
		return
	}
	q := r.URL.Query()

	state := q.Get("filter[deliveryState]")
	if state != "" && !slices.Contains(webhookDeliveryStates, state) {
		s.parameterError(w, fmt.Sprintf("'%s' is not a valid value for 'filter[deliveryState]'", state))
		return
	}
	var after, before time.Time
	for key, bound := range map[string]*time.Time{"filter[createdDateTimeAtOrAfter]": &after, "filter[createdDateTimeAtBefore]": &before} {
		if v := q.Get(key); v != "" {
			t, err := time.Parse(time.RFC3339, v)
			if err != nil {
				s.parameterError(w, fmt.Sprintf("'%s' is not a valid date-time for '%s'", v, key))
				return
			}
			*bound = t
		}
	}
	include := q.Get("include")
	if include != "" && include != "event" {
		s.parameterError(w, fmt.Sprintf("'%s' is not a valid value for 'include', the only possible value is 'event'", include))
		return
	}

	var matched []*webhookDelivery
	for _, d := range s.webhookDeliveries[id] {
		created, _ := time.Parse(time.RFC3339, d.CreatedDateTime)
		switch {
		case state != "" && d.DeliveryState != state:
		case !after.IsZero() && created.Before(after):
		case !before.IsZero() && !created.Before(before):
		default:
			matched = append(matched, d)
		}
	}

	start, end, meta, links, ok := s.paginate(w, r, len(matched))
	if !ok {
		return
	}
	data := []any{}
	included := []any{}
	for _, d := range matched[start:end] {
		data = append(data, s.webhookDeliveryResource(h, d))
		included = append(included, webhookEventResource(d))
	}
	doc := map[string]any{"data": data, "links": links, "meta": meta}
	if include == "event" {
		doc["included"] = included
	}
	writeJSON(w, http.StatusOK, doc)
}
