// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package webhooks_test

import (
	"context"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/neilmartin83/terraform-provider-axm/internal/acctest"
	"github.com/neilmartin83/terraform-provider-axm/internal/resources/webhooks"
)

func TestWebhooksDataSourceMetadata(t *testing.T) {
	ds := webhooks.NewWebhooksDataSource()
	resp := datasource.MetadataResponse{}
	ds.Metadata(context.Background(), datasource.MetadataRequest{ProviderTypeName: "axm"}, &resp)
	if resp.TypeName != "axm_webhooks" {
		t.Fatalf("expected axm_webhooks, got %q", resp.TypeName)
	}
}

func TestAccWebhooksDataSource(t *testing.T) {
	acctest.PreCheckBusiness(t)
	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { acctest.PreCheckBusiness(t) },
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config: `data "axm_webhooks" "all" {}`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttrSet("data.axm_webhooks.all", "id"),
			),
		}},
	})
}
