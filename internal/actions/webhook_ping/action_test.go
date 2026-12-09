// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package webhook_ping_test

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"reflect"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/action"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/neilmartin83/terraform-provider-axm/internal/acctest"
	"github.com/neilmartin83/terraform-provider-axm/internal/actions/webhook_ping"
	"github.com/neilmartin83/terraform-provider-axm/internal/fakeapple"
)

func TestWebhookPingActionMetadata(t *testing.T) {
	resp := action.MetadataResponse{}
	webhook_ping.NewWebhookPingAction().Metadata(context.Background(), action.MetadataRequest{ProviderTypeName: "axm"}, &resp)
	if resp.TypeName != "axm_webhook_ping" {
		t.Fatalf("expected axm_webhook_ping, got %q", resp.TypeName)
	}
}

// pingConfig invokes the action once, when terraform_data.trigger is created, which is how terraform-plugin-testing (which has no -invoke step) runs an action through the real Terraform protocol.
func pingConfig(webhookID string) string {
	return fmt.Sprintf(`
action "axm_webhook_ping" "test" {
  config {
    webhook_id = %q
  }
}

resource "terraform_data" "trigger" {
  input = "ping"

  lifecycle {
    action_trigger {
      events  = [after_create]
      actions = [action.axm_webhook_ping.test]
    }
  }
}
`, webhookID)
}

func TestWebhookPingAction(t *testing.T) {
	s := fakeapple.New(t)
	id := s.AddWebhook("hook", "https://example.com/hook", "ORG_DEVICE_ATTRIBUTE_CHANGED")
	acctest.UseFake(t, s)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config: pingConfig(id),
			PostApplyFunc: func() {
				if got := s.WebhookPings(id); got != 1 {
					t.Errorf("expected one ping for the webhook, got %d", got)
				}
			},
		}},
	})

	var bodies []string
	for _, r := range s.Requests() {
		if r.Method == "POST" && r.Path == "/v1/webhookPings" {
			bodies = append(bodies, r.Body)
		}
	}
	if len(bodies) != 1 {
		t.Fatalf("expected exactly one POST /v1/webhookPings, got %d", len(bodies))
	}
	var got, want map[string]any
	if err := json.Unmarshal([]byte(bodies[0]), &got); err != nil {
		t.Fatalf("ping body is not JSON: %v", err)
	}
	_ = json.Unmarshal(fmt.Appendf(nil, `{"data":{"type":"webhookPings","relationships":{"webhook":{"data":{"type":"webhooks","id":%q}}}}}`, id), &want)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("unexpected ping body:\n got %v\nwant %v", got, want)
	}
}

func TestWebhookPingAction_unknownWebhook(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config:      pingConfig("no-such-webhook"),
			ExpectError: regexp.MustCompile(`(?s)Webhook Ping Failed.*no-such-webhook`),
		}},
	})
}

func TestWebhookPingAction_emptyWebhookID(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config:      pingConfig(""),
			ExpectError: regexp.MustCompile(`(?s)webhook_id.*at least 1`),
		}},
	})
	if n := s.CountRequests("POST", "/v1/webhookPings"); n != 0 {
		t.Errorf("expected no ping request, got %d", n)
	}
}

func TestWebhookPingAction_invoke(t *testing.T) {
	s := fakeapple.New(t)
	id := s.AddWebhook("hook", "https://example.com/hook", "ORG_DEVICE_ATTRIBUTE_CHANGED")
	acctest.UseFake(t, s)

	out, err := acctest.InvokeAction(t, fmt.Sprintf(`
action "axm_webhook_ping" "test" {
  config {
    webhook_id = %q
  }
}
`, id), "action.axm_webhook_ping.test")
	if err != nil {
		t.Fatalf("terraform apply -invoke: %v\n%s", err, out)
	}
	if got := s.WebhookPings(id); got != 1 {
		t.Errorf("expected one ping for the webhook, got %d\n%s", got, out)
	}
	if !regexp.MustCompile(`Apple accepted ping \S+ for webhook ` + id).MatchString(out) {
		t.Errorf("expected the progress message in Terraform's output:\n%s", out)
	}
}

// webhookConfig is the pattern in the action's example: the webhook triggers a ping of itself after it is created or updated.
func webhookConfig(name string) string {
	return fmt.Sprintf(`
resource "axm_webhook" "test" {
  name              = %q
  enabled           = true
  event_types       = ["ORG_DEVICE_ATTRIBUTE_CHANGED"]
  secret_wo         = "s3cret"
  secret_wo_version = 1
  url               = "https://example.com/hook"

  lifecycle {
    action_trigger {
      events  = [after_create, after_update]
      actions = [action.axm_webhook_ping.test]
    }
  }
}

action "axm_webhook_ping" "test" {
  config {
    webhook_id = axm_webhook.test.id
  }
}
`, name)
}

func TestWebhookPingAction_triggeredByWebhook(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)
	var id string

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: webhookConfig("hook"),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttrWith("axm_webhook.test", "id", func(v string) error { id = v; return nil }),
					func(*terraform.State) error {
						if got := s.WebhookPings(id); got != 1 {
							return fmt.Errorf("expected one ping after create, got %d", got)
						}
						return nil
					},
				),
			},
			{
				Config: webhookConfig("renamed hook"),
				Check: func(*terraform.State) error {
					if got := s.WebhookPings(id); got != 2 {
						return fmt.Errorf("expected a second ping after the update, got %d", got)
					}
					return nil
				},
			},
		},
	})
}
