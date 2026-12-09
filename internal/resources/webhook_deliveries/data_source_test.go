// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package webhook_deliveries_test

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/knownvalue"
	"github.com/hashicorp/terraform-plugin-testing/statecheck"
	"github.com/hashicorp/terraform-plugin-testing/tfjsonpath"

	"github.com/neilmartin83/terraform-provider-axm/internal/acctest"
	"github.com/neilmartin83/terraform-provider-axm/internal/fakeapple"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/webhook_deliveries"
)

func TestWebhookDeliveriesDataSourceMetadata(t *testing.T) {
	ds := webhook_deliveries.NewWebhookDeliveriesDataSource()
	resp := datasource.MetadataResponse{}
	ds.Metadata(context.Background(), datasource.MetadataRequest{ProviderTypeName: "axm"}, &resp)
	if resp.TypeName != "axm_webhook_deliveries" {
		t.Fatalf("expected axm_webhook_deliveries, got %q", resp.TypeName)
	}
}

func TestAccWebhookDeliveriesDataSource(t *testing.T) {
	acctest.PreCheckBusiness(t)
	webhookID := os.Getenv("AXM_TEST_WEBHOOK_ID")
	if webhookID == "" {
		t.Skip("AXM_TEST_WEBHOOK_ID must be set for this test")
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheckBusiness(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`data "axm_webhook_deliveries" "test" { webhook_id = %q }`, webhookID),
			Check:  resource.TestCheckResourceAttrSet("data.axm_webhook_deliveries.test", "id"),
		}},
	})
}

// seedDeliveries gives a webhook three deliveries: succeeded on 1 Nov, failed on 10 Nov and pending on 20 Nov 2026.
func seedDeliveries(t *testing.T) (*fakeapple.Server, string) {
	t.Helper()
	s := fakeapple.New(t)
	id := s.AddWebhook("hook", "https://example.com/hook", "ORG_DEVICE_ATTRIBUTE_CHANGED")
	s.AddWebhookDelivery(id, fakeapple.WebhookDeliverySeed{
		CreatedDateTime: "2026-11-01T08:00:00Z", DeliveryState: "SUCCEEDED", SentDateTime: "2026-11-01T08:00:01Z",
		HTTPStatusCode: 200, ResponseBody: "OK", EventType: "ORG_DEVICE_ATTRIBUTE_CHANGED", EventPayload: `{"serialNumber":"A"}`,
	})
	s.AddWebhookDelivery(id, fakeapple.WebhookDeliverySeed{
		CreatedDateTime: "2026-11-10T08:00:00Z", DeliveryState: "FAILED", ErrorMessage: "connection refused", Redelivery: true,
		SentDateTime: "2026-11-10T08:00:01Z", EventType: "ORG_DEVICE_RELATIONSHIP_WARRANTY_CHANGED", EventPayload: "{}", IsPingEvent: true,
	})
	s.AddWebhookDelivery(id, fakeapple.WebhookDeliverySeed{
		CreatedDateTime: "2026-11-20T08:00:00Z", DeliveryState: "PENDING", EventType: "ORG_DEVICE_ATTRIBUTE_CHANGED", EventPayload: "{}",
	})
	acctest.UseFake(t, s)
	return s, id
}

func deliveriesConfig(webhookID, extra string) string {
	return fmt.Sprintf(`
data "axm_webhook_deliveries" "test" {
  webhook_id = %q
%s
}
`, webhookID, extra)
}

func deliveryIDs(name string, states ...string) []statecheck.StateCheck {
	checks := []statecheck.StateCheck{
		statecheck.ExpectKnownValue(name, tfjsonpath.New("deliveries"), knownvalue.ListSizeExact(len(states))),
	}
	for i, state := range states {
		checks = append(checks, statecheck.ExpectKnownValue(name, tfjsonpath.New("deliveries").AtSliceIndex(i).AtMapKey("delivery_state"), knownvalue.StringExact(state)))
	}
	return checks
}

func TestWebhookDeliveriesDataSource_unfiltered(t *testing.T) {
	_, id := seedDeliveries(t)
	const name = "data.axm_webhook_deliveries.test"
	checks := append(deliveryIDs(name, "SUCCEEDED", "FAILED", "PENDING"),
		statecheck.ExpectKnownValue(name, tfjsonpath.New("deliveries").AtSliceIndex(1).AtMapKey("error_message"), knownvalue.StringExact("connection refused")),
		statecheck.ExpectKnownValue(name, tfjsonpath.New("deliveries").AtSliceIndex(1).AtMapKey("redelivery"), knownvalue.Bool(true)),
		statecheck.ExpectKnownValue(name, tfjsonpath.New("deliveries").AtSliceIndex(0).AtMapKey("response_http_status_code"), knownvalue.Int64Exact(200)),
		statecheck.ExpectKnownValue(name, tfjsonpath.New("deliveries").AtSliceIndex(0).AtMapKey("request_url"), knownvalue.StringExact("https://example.com/hook")),
		statecheck.ExpectKnownValue(name, tfjsonpath.New("deliveries").AtSliceIndex(0).AtMapKey("event"), knownvalue.Null()),
	)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps:                    []resource.TestStep{{Config: deliveriesConfig(id, ""), ConfigStateChecks: checks}},
	})
}

// TestWebhookDeliveriesDataSource_deliveryStateFilter checks that delivery_state takes one state, as Apple documents filter[deliveryState], and sends it as it is.
func TestWebhookDeliveriesDataSource_deliveryStateFilter(t *testing.T) {
	s, id := seedDeliveries(t)
	const name = "data.axm_webhook_deliveries.test"
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:            deliveriesConfig(id, `delivery_state = "FAILED"`),
				ConfigStateChecks: deliveryIDs(name, "FAILED"),
			},
			{
				Config:            deliveriesConfig(id, `delivery_state = "PENDING"`),
				ConfigStateChecks: deliveryIDs(name, "PENDING"),
			},
		},
	})
	for _, want := range []string{"FAILED", "PENDING"} {
		if !hasQuery(s, "filter[deliveryState]", want) {
			t.Errorf("expected filter[deliveryState]=%s in the requests, got %v", want, s.Requests())
		}
	}
}

func TestWebhookDeliveriesDataSource_createdDateFilters(t *testing.T) {
	s, id := seedDeliveries(t)
	const name = "data.axm_webhook_deliveries.test"
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config:            deliveriesConfig(id, `created_date_time_at_or_after = "2026-11-10T08:00:00Z"`),
				ConfigStateChecks: deliveryIDs(name, "FAILED", "PENDING"),
			},
			{
				Config:            deliveriesConfig(id, `created_date_time_at_before = "2026-11-10T08:00:00Z"`),
				ConfigStateChecks: deliveryIDs(name, "SUCCEEDED"),
			},
			{
				Config: deliveriesConfig(id, `
  created_date_time_at_or_after = "2026-11-02T00:00:00Z"
  created_date_time_at_before   = "2026-11-15T00:00:00Z"
  delivery_state                = "FAILED"`),
				ConfigStateChecks: deliveryIDs(name, "FAILED"),
			},
		},
	})
	if !hasQuery(s, "filter[createdDateTimeAtOrAfter]", "2026-11-02T00:00:00Z") || !hasQuery(s, "filter[createdDateTimeAtBefore]", "2026-11-15T00:00:00Z") {
		t.Errorf("expected both created date filters in the requests, got %v", s.Requests())
	}
}

func TestWebhookDeliveriesDataSource_includeEvent(t *testing.T) {
	s, id := seedDeliveries(t)
	const name = "data.axm_webhook_deliveries.test"
	event := func(i int, attr string) tfjsonpath.Path {
		return tfjsonpath.New("deliveries").AtSliceIndex(i).AtMapKey("event").AtMapKey(attr)
	}
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config: deliveriesConfig(id, `include_event = true`),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue(name, event(0, "event_type"), knownvalue.StringExact("ORG_DEVICE_ATTRIBUTE_CHANGED")),
				statecheck.ExpectKnownValue(name, event(0, "payload"), knownvalue.StringExact(`{"serialNumber":"A"}`)),
				statecheck.ExpectKnownValue(name, event(0, "is_ping_event"), knownvalue.Bool(false)),
				statecheck.ExpectKnownValue(name, event(0, "created_date_time"), knownvalue.StringExact("2026-11-01T08:00:00Z")),
				statecheck.ExpectKnownValue(name, event(1, "event_type"), knownvalue.StringExact("ORG_DEVICE_RELATIONSHIP_WARRANTY_CHANGED")),
				statecheck.ExpectKnownValue(name, event(1, "is_ping_event"), knownvalue.Bool(true)),
				statecheck.ExpectKnownValue(name, tfjsonpath.New("deliveries").AtSliceIndex(1).AtMapKey("event").AtMapKey("id"),
					knownvalue.NotNull()),
			},
		}},
	})
	if !hasQuery(s, "include", "event") {
		t.Errorf("expected include=event in the requests, got %v", s.Requests())
	}
}

func TestWebhookDeliveriesDataSource_includeEventFalseSendsNothing(t *testing.T) {
	s, id := seedDeliveries(t)
	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config: deliveriesConfig(id, `include_event = false`),
			ConfigStateChecks: []statecheck.StateCheck{
				statecheck.ExpectKnownValue("data.axm_webhook_deliveries.test", tfjsonpath.New("deliveries").AtSliceIndex(0).AtMapKey("event"), knownvalue.Null()),
			},
		}},
	})
	for _, r := range s.Requests() {
		if r.Query.Has("include") {
			t.Errorf("include_event = false must not send include, got %v", r.Query)
		}
	}
}

func TestWebhookDeliveriesDataSource_invalidFilters(t *testing.T) {
	_, id := seedDeliveries(t)
	for name, tc := range map[string]struct{ extra, want string }{
		"state":     {`delivery_state = "DELIVERED"`, `DELIVERED`},
		"list":      {`delivery_state = ["FAILED"]`, `Incorrect attribute value type`},
		"empty":     {`delivery_state = ""`, `at least 1`},
		"timestamp": {`created_date_time_at_or_after = "yesterday"`, `RFC 3339`},
	} {
		t.Run(name, func(t *testing.T) {
			resource.UnitTest(t, resource.TestCase{
				ProtoV6ProviderFactories: acctest.ProviderFactories,
				Steps:                    []resource.TestStep{{Config: deliveriesConfig(id, tc.extra), ExpectError: regexp.MustCompile(tc.want)}},
			})
		})
	}
}

func hasQuery(s *fakeapple.Server, key, value string) bool {
	for _, r := range s.Requests() {
		if r.Query.Get(key) == value {
			return true
		}
	}
	return false
}
