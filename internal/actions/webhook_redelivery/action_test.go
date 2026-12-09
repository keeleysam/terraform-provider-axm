// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package webhook_redelivery_test

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/action"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/neilmartin83/terraform-provider-axm/internal/acctest"
	"github.com/neilmartin83/terraform-provider-axm/internal/actions/webhook_redelivery"
	"github.com/neilmartin83/terraform-provider-axm/internal/fakeapple"
)

func TestWebhookRedeliveryActionMetadata(t *testing.T) {
	resp := action.MetadataResponse{}
	webhook_redelivery.NewWebhookRedeliveryAction().Metadata(context.Background(), action.MetadataRequest{ProviderTypeName: "axm"}, &resp)
	if resp.TypeName != "axm_webhook_redelivery" {
		t.Fatalf("expected axm_webhook_redelivery, got %q", resp.TypeName)
	}
}

// redeliveryConfig invokes the action once, when terraform_data.trigger is created, which is how terraform-plugin-testing (which has no -invoke step) runs an action through the real Terraform protocol.
func redeliveryConfig(deliveryID string) string {
	return fmt.Sprintf(`
action "axm_webhook_redelivery" "test" {
  config {
    delivery_id = %q
  }
}

resource "terraform_data" "trigger" {
  input = "redeliver"

  lifecycle {
    action_trigger {
      events  = [after_create]
      actions = [action.axm_webhook_redelivery.test]
    }
  }
}
`, deliveryID)
}

// seedFailedDelivery gives a webhook one failed delivery and points the provider at the fake.
func seedFailedDelivery(t *testing.T) (*fakeapple.Server, string) {
	t.Helper()
	s := fakeapple.New(t)
	webhookID := s.AddWebhook("hook", "https://example.com/hook", "ORG_DEVICE_ATTRIBUTE_CHANGED")
	deliveryID := s.AddWebhookDelivery(webhookID, fakeapple.WebhookDeliverySeed{
		CreatedDateTime: "2026-11-10T08:00:00Z", DeliveryState: "FAILED", ErrorMessage: "connection refused",
		SentDateTime: "2026-11-10T08:00:01Z", EventType: "ORG_DEVICE_ATTRIBUTE_CHANGED", EventPayload: "{}",
	})
	acctest.UseFake(t, s)
	return s, deliveryID
}

func TestWebhookRedeliveryAction(t *testing.T) {
	s, deliveryID := seedFailedDelivery(t)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config: redeliveryConfig(deliveryID),
			PostApplyFunc: func() {
				if got := s.Redeliveries(); !slices.Equal(got, []string{deliveryID}) {
					t.Errorf("expected one redelivery of %s, got %v", deliveryID, got)
				}
			},
		}},
	})

	var bodies []string
	for _, r := range s.Requests() {
		if r.Method == "POST" && r.Path == "/v1/webhookDeliveries" {
			bodies = append(bodies, r.Body)
		}
	}
	if len(bodies) != 1 {
		t.Fatalf("expected exactly one POST /v1/webhookDeliveries, got %d", len(bodies))
	}
	var got, want map[string]any
	if err := json.Unmarshal([]byte(bodies[0]), &got); err != nil {
		t.Fatalf("redelivery body is not JSON: %v", err)
	}
	_ = json.Unmarshal(fmt.Appendf(nil, `{"data":{"type":"webhookDeliveries","relationships":{"template":{"data":{"type":"webhookDeliveries","id":%q}}}}}`, deliveryID), &want)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("unexpected redelivery body:\n got %v\nwant %v", got, want)
	}
}

func TestWebhookRedeliveryAction_pending(t *testing.T) {
	s, deliveryID := seedFailedDelivery(t)
	s.SetRedeliveryOutcome(fakeapple.RedeliveryOutcome{DeliveryState: "PENDING"})

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps:                    []resource.TestStep{{Config: redeliveryConfig(deliveryID)}},
	})
	if got := s.Redeliveries(); len(got) != 1 {
		t.Errorf("expected one redelivery, got %v", got)
	}
}

func TestWebhookRedeliveryAction_failed(t *testing.T) {
	s, deliveryID := seedFailedDelivery(t)
	s.SetRedeliveryOutcome(fakeapple.RedeliveryOutcome{DeliveryState: "FAILED", HTTPStatusCode: 503, ErrorMessage: "endpoint unavailable"})

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config:      redeliveryConfig(deliveryID),
			ExpectError: regexp.MustCompile(`(?s)Webhook Redelivery Failed.*endpoint unavailable.*503`),
		}},
	})
}

func TestWebhookRedeliveryAction_unknownDelivery(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config:      redeliveryConfig("no-such-delivery"),
			ExpectError: regexp.MustCompile(`(?s)Webhook Redelivery Failed.*no-such-delivery`),
		}},
	})
}

func TestWebhookRedeliveryAction_invoke(t *testing.T) {
	s, deliveryID := seedFailedDelivery(t)

	out, err := acctest.InvokeAction(t, fmt.Sprintf(`
action "axm_webhook_redelivery" "test" {
  config {
    delivery_id = %q
  }
}
`, deliveryID), "action.axm_webhook_redelivery.test")
	if err != nil {
		t.Fatalf("terraform apply -invoke: %v\n%s", err, out)
	}
	if got := s.Redeliveries(); !slices.Equal(got, []string{deliveryID}) {
		t.Errorf("expected one redelivery of %s, got %v\n%s", deliveryID, got, out)
	}
	if !regexp.MustCompile(`Apple sent delivery ` + deliveryID + ` again as delivery \S+ \(SUCCEEDED, endpoint HTTP status 200\)`).MatchString(out) {
		t.Errorf("expected the progress message in Terraform's output:\n%s", out)
	}
}
