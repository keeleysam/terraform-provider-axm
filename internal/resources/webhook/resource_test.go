// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package webhook_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	tfresource "github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/neilmartin83/terraform-provider-axm/internal/acctest"
	"github.com/neilmartin83/terraform-provider-axm/internal/client"
	"github.com/neilmartin83/terraform-provider-axm/internal/fakeapple"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/webhook"
)

func TestWebhookResourceMetadata(t *testing.T) {
	r := webhook.NewWebhookResource()
	resp := tfresource.MetadataResponse{}
	r.Metadata(context.Background(), tfresource.MetadataRequest{ProviderTypeName: "axm"}, &resp)
	if resp.TypeName != "axm_webhook" {
		t.Fatalf("expected axm_webhook, got %q", resp.TypeName)
	}
}

func TestWebhookResourceSchema(t *testing.T) {
	r := webhook.NewWebhookResource()
	resp := tfresource.SchemaResponse{}
	r.Schema(context.Background(), tfresource.SchemaRequest{}, &resp)

	secret, ok := resp.Schema.Attributes["secret_wo"].(schema.StringAttribute)
	if !ok {
		t.Fatal("secret is not a StringAttribute")
	}
	if !secret.Required || !secret.WriteOnly || !secret.Sensitive {
		t.Errorf("secret must be required, write-only, and sensitive: %#v", secret)
	}
	if attr, ok := resp.Schema.Attributes["secret_wo_version"]; !ok || !attr.IsRequired() {
		t.Error("secret_wo_version must be required")
	}

	eventTypes, ok := resp.Schema.Attributes["event_types"].(schema.SetAttribute)
	if !ok {
		t.Fatal("event_types is not a SetAttribute")
	}
	if !eventTypes.Required {
		t.Error("event_types must be required")
	}
}

func TestAccWebhookResource_basic(t *testing.T) {
	acctest.PreCheckBusiness(t)
	webhookURL := os.Getenv("AXM_TEST_WEBHOOK_URL")
	secret := os.Getenv("AXM_TEST_WEBHOOK_SECRET")
	if webhookURL == "" || secret == "" {
		t.Skip("AXM_TEST_WEBHOOK_URL and AXM_TEST_WEBHOOK_SECRET must be set to create a webhook")
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheckBusiness(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
					resource "axm_webhook" "test" {
						name        = "tf-acc-webhook"
						event_types = ["ORG_DEVICE_ATTRIBUTE_CHANGED"]
						secret_wo   = %q
						secret_wo_version = 1
						url         = %q
					}
				`, secret, webhookURL),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("axm_webhook.test", "id"),
					resource.TestCheckResourceAttr("axm_webhook.test", "name", "tf-acc-webhook"),
					resource.TestCheckResourceAttr("axm_webhook.test", "enabled", "true"),
					resource.TestCheckResourceAttr("axm_webhook.test", "event_types.#", "1"),
					resource.TestCheckResourceAttr("axm_webhook.test", "url", webhookURL),
					resource.TestCheckNoResourceAttr("axm_webhook.test", "secret_wo"),
					resource.TestCheckResourceAttr("axm_webhook.test", "secret_wo_version", "1"),
				),
			},
			{
				Config: fmt.Sprintf(`
					resource "axm_webhook" "test" {
						name        = "tf-acc-webhook-updated"
						enabled     = false
						event_types = ["ORG_DEVICE_RELATIONSHIP_ASSIGNED_SERVER_CHANGED"]
						secret_wo   = %q
						secret_wo_version = 2
						url         = %q
					}
				`, secret, webhookURL),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("axm_webhook.test", "name", "tf-acc-webhook-updated"),
					resource.TestCheckResourceAttr("axm_webhook.test", "enabled", "false"),
					resource.TestCheckResourceAttr("axm_webhook.test", "event_types.#", "1"),
					resource.TestCheckNoResourceAttr("axm_webhook.test", "secret_wo"),
					resource.TestCheckResourceAttr("axm_webhook.test", "secret_wo_version", "2"),
				),
			},
		},
	})
}

func TestAccWebhookResource_liveCRUD(t *testing.T) {
	acctest.PreCheckBusiness(t)

	teamID := os.Getenv("AXM_TEAM_ID")
	if teamID == "" {
		teamID = os.Getenv("AXM_CLIENT_ID")
	}
	c, err := client.New(client.ClientOptions{
		BaseURL:    "https://api-business.apple.com",
		TeamID:     teamID,
		ClientID:   os.Getenv("AXM_CLIENT_ID"),
		KeyID:      os.Getenv("AXM_KEY_ID"),
		Scope:      os.Getenv("AXM_SCOPE"),
		PrivateKey: os.Getenv("AXM_PRIVATE_KEY"),
	})
	if err != nil {
		t.Fatalf("failed to initialize Apple API client: %v", err)
	}

	webhookURL := "https://webhook-test.invalid/terraform-provider-axm"
	secret := os.Getenv("AXM_TEST_WEBHOOK_SECRET")
	if secret == "" {
		secretBytes := make([]byte, 32)
		if _, err := rand.Read(secretBytes); err != nil {
			t.Fatalf("failed to generate temporary webhook secret: %v", err)
		}
		secret = hex.EncodeToString(secretBytes)
	}
	name := fmt.Sprintf("tf-acc-webhook-%d", time.Now().UnixNano())

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheckBusiness(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: fmt.Sprintf(`
					resource "axm_webhook" "test" {
						name              = %q
						enabled           = false
						event_types       = ["ORG_DEVICE_ATTRIBUTE_CHANGED"]
						secret_wo         = %q
						secret_wo_version = 1
						url               = %q
					}
				`, name, secret, webhookURL),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("axm_webhook.test", "id"),
					resource.TestCheckResourceAttr("axm_webhook.test", "enabled", "false"),
					resource.TestCheckResourceAttr("axm_webhook.test", "secret_wo_version", "1"),
					resource.TestCheckNoResourceAttr("axm_webhook.test", "secret_wo"),
				),
			},
			{
				Config: fmt.Sprintf(`
					resource "axm_webhook" "test" {
						name              = %q
						enabled           = false
						event_types       = ["ORG_DEVICE_ATTRIBUTE_CHANGED"]
						secret_wo         = %q
						secret_wo_version = 2
						url               = %q
					}
				`, name+"-updated", secret, webhookURL),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("axm_webhook.test", "name", name+"-updated"),
					resource.TestCheckResourceAttr("axm_webhook.test", "secret_wo_version", "2"),
					resource.TestCheckNoResourceAttr("axm_webhook.test", "secret_wo"),
				),
			},
		},
	})

	webhooks, err := c.GetWebhooks(context.Background(), nil)
	if err != nil {
		t.Fatalf("failed to verify webhook cleanup: %v", err)
	}
	for _, webhook := range webhooks {
		if webhook.Attributes.Name == name || webhook.Attributes.Name == name+"-updated" {
			t.Fatalf("test webhook %q still exists after acceptance test cleanup", webhook.Attributes.Name)
		}
	}
}

const addr = "axm_webhook.test"

func webhookConfig(name, eventTypes, secret string, version int) string {
	return fmt.Sprintf(`
resource "axm_webhook" "test" {
  name              = %q
  event_types       = %s
  secret_wo         = %q
  secret_wo_version = %d
  url               = "https://example.com/hooks/apple"
}
`, name, eventTypes, secret, version)
}

func captureID(name string, id *string) resource.TestCheckFunc {
	return func(st *terraform.State) error {
		rs, ok := st.RootModule().Resources[name]
		if !ok {
			return fmt.Errorf("%s not in state", name)
		}
		*id = rs.Primary.ID
		return nil
	}
}

func check(f func() error) resource.TestCheckFunc {
	return func(*terraform.State) error { return f() }
}

func checkDeleted(s *fakeapple.Server, id *string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		if *id == "" {
			return fmt.Errorf("webhook ID was never captured")
		}
		if !s.Webhook(*id).Deleted {
			return fmt.Errorf("webhook %s was not deleted", *id)
		}
		return nil
	}
}

func TestWebhook_eventTypesOrder(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)
	var id string
	const warranty, attribute = "ORG_DEVICE_RELATIONSHIP_WARRANTY_CHANGED", "ORG_DEVICE_ATTRIBUTE_CHANGED"
	forward := fmt.Sprintf("[%q, %q]", warranty, attribute)
	reversed := fmt.Sprintf("[%q, %q]", attribute, warranty)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             checkDeleted(s, &id),
		Steps: []resource.TestStep{
			{
				Config: webhookConfig("order", forward, "s3cret", 1),
				Check: resource.ComposeAggregateTestCheckFunc(
					captureID(addr, &id),
					resource.TestCheckResourceAttr(addr, "event_types.#", "2"),
				),
			},
			{
				Config: webhookConfig("order", reversed, "s3cret", 1),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectEmptyPlan()},
				},
			},
			{
				Config: webhookConfig("order-renamed", reversed, "s3cret", 1),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(addr, plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue(addr, tfjsonpath.New("id"), knownvalue.NotNull()),
						plancheck.ExpectKnownValue(addr, tfjsonpath.New("created_date_time"), knownvalue.NotNull()),
						plancheck.ExpectUnknownValue(addr, tfjsonpath.New("updated_date_time")),
					},
				},
				Check: check(func() error {
					for _, r := range s.Requests() {
						if r.Method == "PATCH" && (strings.Contains(r.Body, "eventTypes") || strings.Contains(r.Body, "secret")) {
							return fmt.Errorf("a rename sent unchanged event types or the secret: %s", r.Body)
						}
					}
					if st := s.Webhook(id); st.Name != "order-renamed" || st.SecretUpdates != 0 {
						return fmt.Errorf("after rename: %+v", st)
					}
					return nil
				}),
			},
		},
	})
}

func TestWebhook_enabledOmittedDefaultsToTrue(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)
	var id string
	var patchesBefore int
	events := `["ORG_DEVICE_ATTRIBUTE_CHANGED"]`
	patches := func() []string {
		var out []string
		for _, r := range s.Requests() {
			if r.Method == "PATCH" && r.Path == "/v1/webhooks/"+id {
				out = append(out, r.Body)
			}
		}
		return out
	}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             checkDeleted(s, &id),
		Steps: []resource.TestStep{
			{
				Config: webhookConfig("default-enabled", events, "s3cret", 1),
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("enabled"), knownvalue.Bool(true)),
				},
				Check: resource.ComposeAggregateTestCheckFunc(
					captureID(addr, &id),
					check(func() error {
						for _, r := range s.Requests() {
							if r.Method == "POST" && r.Path == "/v1/webhooks" && !strings.Contains(r.Body, `"enabled":true`) {
								return fmt.Errorf("create did not send enabled = true: %s", r.Body)
							}
						}
						return nil
					}),
				),
			},
			{
				PreConfig: func() {
					s.SetWebhookEnabled(id, false)
					patchesBefore = len(patches())
				},
				Config: webhookConfig("default-enabled", events, "s3cret", 1),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction(addr, plancheck.ResourceActionUpdate),
						plancheck.ExpectKnownValue(addr, tfjsonpath.New("enabled"), knownvalue.Bool(true)),
					},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("enabled"), knownvalue.Bool(true)),
				},
				Check: check(func() error {
					sent := patches()[patchesBefore:]
					if len(sent) != 1 || !strings.Contains(sent[0], `"enabled":true`) {
						return fmt.Errorf("PATCH bodies = %q, want one sending enabled = true", sent)
					}
					if st := s.Webhook(id); !st.Enabled {
						return fmt.Errorf("after apply: %+v, want enabled = true", st)
					}
					return nil
				}),
			},
		},
	})
}

func TestWebhook_importByIdentity(t *testing.T) {
	s := fakeapple.New(t)
	acctest.UseFake(t, s)
	id := s.AddWebhook("identity-hook", "https://example.com/hooks/apple", "ORG_DEVICE_ATTRIBUTE_CHANGED")
	config := webhookConfig("identity-hook", `["ORG_DEVICE_ATTRIBUTE_CHANGED"]`, "imported-secret", 1)
	importBlock := fmt.Sprintf("import {\n  to = %s\n  identity = {\n    id = %q\n  }\n}\n", addr, id)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		CheckDestroy:             checkDeleted(s, &id),
		Steps: []resource.TestStep{
			{
				Config: importBlock + config,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{plancheck.ExpectResourceAction(addr, plancheck.ResourceActionUpdate)},
				},
				ConfigStateChecks: []statecheck.StateCheck{
					statecheck.ExpectIdentity(addr, map[string]knownvalue.Check{"id": knownvalue.StringExact(id)}),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("id"), knownvalue.StringExact(id)),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("secret_wo_version"), knownvalue.Int64Exact(1)),
					statecheck.ExpectKnownValue(addr, tfjsonpath.New("secret_wo"), knownvalue.Null()),
				},
				Check: check(func() error {
					if st := s.Webhook(id); st.Secret != "imported-secret" || st.SecretUpdates != 1 {
						return fmt.Errorf("the first apply after import must send the secret once: %+v", st)
					}
					return nil
				}),
			},
			{
				Config:                  config,
				ResourceName:            addr,
				ImportState:             true,
				ImportStateKind:         resource.ImportCommandWithID,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"secret_wo_version", "timeouts"},
			},
		},
	})
}
