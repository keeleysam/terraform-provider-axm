// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package client

import (
	"context"
	"encoding/json/v2"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

// webhookActionServer serves one canned response to a POST at path and records the decoded request body.
func webhookActionServer(t *testing.T, path string, status int, response string, body *map[string]any) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != path {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		if ct := r.Header.Get("Content-Type"); ct != "application/json" {
			t.Errorf("expected Content-Type application/json, got %q", ct)
		}
		raw, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(raw, body); err != nil {
			t.Errorf("request body is not JSON: %v: %s", err, raw)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(response))
	}))
	t.Cleanup(server.Close)
	return server
}

func decodeJSON(t *testing.T, s string) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatalf("bad JSON in test: %v", err)
	}
	return v
}

// The request and response bodies are the examples from Apple's "Create a Webhook Ping" page.
func TestCreateWebhookPing(t *testing.T) {
	var body map[string]any
	server := webhookActionServer(t, "/v1/webhookPings", http.StatusCreated,
		`{"data":{"type":"webhookPings","id":"ping-13579"},"links":{"self":"https://api-business.apple.com/v1/webhookPings/ping-13579"}}`, &body)

	id, err := newTestClient(t, server).CreateWebhookPing(context.Background(), "webhook-12345")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if id != "ping-13579" {
		t.Errorf("expected ping ID ping-13579, got %q", id)
	}
	want := decodeJSON(t, `{"data":{"type":"webhookPings","relationships":{"webhook":{"data":{"type":"webhooks","id":"webhook-12345"}}}}}`)
	if !reflect.DeepEqual(body, want) {
		t.Errorf("unexpected request body:\n got %v\nwant %v", body, want)
	}
}

// Apple documents no 404 for these endpoints; an unknown target is a 409 entity error.
func TestCreateWebhookPing_unknownTarget(t *testing.T) {
	var body map[string]any
	server := webhookActionServer(t, "/v1/webhookPings", http.StatusConflict,
		`{"errors":[{"status":"409","code":"ENTITY_ERROR.RELATIONSHIP.INVALID","title":"The provided entity is invalid","detail":"no such webhook"}]}`, &body)

	if _, err := newTestClient(t, server).CreateWebhookPing(context.Background(), "missing"); !IsConflict(err) {
		t.Fatalf("expected a conflict error, got %v", err)
	}
}

// The request and response bodies are the examples from Apple's "Create a Webhook Delivery" page.
func TestCreateWebhookRedelivery(t *testing.T) {
	var body map[string]any
	server := webhookActionServer(t, "/v1/webhookDeliveries", http.StatusCreated, `{
  "data": {
    "type": "webhookDeliveries",
    "id": "delivery-new-123",
    "attributes": {
      "createdDateTime": "2026-10-02T08:15:00Z",
      "deliveryState": "SUCCEEDED",
      "redelivery": true,
      "sentDateTime": "2026-10-02T08:15:01Z",
      "request": {"url": "https://example.com/webhooks/apple"},
      "response": {"httpStatusCode": 200, "body": "OK"}
    },
    "relationships": {
      "event": {
        "links": {"related": "https://api-business.apple.com/v1/webhookDeliveries/delivery-new-123/event"},
        "data": {"type": "webhookEvents", "id": "event-24680"}
      }
    }
  },
  "links": {"self": "https://api-business.apple.com/v1/webhookDeliveries/delivery-new-123"}
}`, &body)

	got, err := newTestClient(t, server).CreateWebhookRedelivery(context.Background(), "delivery-67890")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := decodeJSON(t, `{"data":{"type":"webhookDeliveries","relationships":{"template":{"data":{"type":"webhookDeliveries","id":"delivery-67890"}}}}}`)
	if !reflect.DeepEqual(body, want) {
		t.Errorf("unexpected request body:\n got %v\nwant %v", body, want)
	}
	a := got.Attributes
	if got.ID != "delivery-new-123" || a.DeliveryState != "SUCCEEDED" || !a.Redelivery || a.Response.HTTPStatusCode != 200 || got.Relationships.Event.Data.ID != "event-24680" {
		t.Errorf("unexpected delivery: %#v", got)
	}
}

func TestCreateWebhookRedelivery_unknownTarget(t *testing.T) {
	var body map[string]any
	server := webhookActionServer(t, "/v1/webhookDeliveries", http.StatusConflict,
		`{"errors":[{"status":"409","code":"ENTITY_ERROR.RELATIONSHIP.INVALID","title":"The provided entity is invalid","detail":"no such delivery"}]}`, &body)

	if _, err := newTestClient(t, server).CreateWebhookRedelivery(context.Background(), "missing"); !IsConflict(err) {
		t.Fatalf("expected a conflict error, got %v", err)
	}
}
