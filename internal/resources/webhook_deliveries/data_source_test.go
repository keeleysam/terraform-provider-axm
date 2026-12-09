// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package webhook_deliveries_test

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/neilmartin83/terraform-provider-axm/internal/acctest"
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
