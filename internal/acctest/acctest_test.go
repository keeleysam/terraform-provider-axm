// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package acctest_test

import (
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"

	"github.com/neilmartin83/terraform-provider-axm/internal/acctest"
	"github.com/neilmartin83/terraform-provider-axm/internal/fakeapple"
)

func TestUseFake(t *testing.T) {
	s := fakeapple.New(t)
	id := s.AddMdmServer("fleet")
	acctest.UseFake(t, s)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: acctest.ProviderFactories,
		Steps: []resource.TestStep{{
			Config: `data "axm_device_management_services" "all" {}`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.axm_device_management_services.all", "servers.#", "1"),
				resource.TestCheckResourceAttr("data.axm_device_management_services.all", "servers.0.id", id),
				resource.TestCheckResourceAttr("data.axm_device_management_services.all", "servers.0.server_name", "fleet"),
			),
		}},
	})

	if s.CountRequests(http.MethodPost, "/auth/oauth2/token") == 0 {
		t.Error("the provider never fetched a token from the fake")
	}
	if s.CountRequests(http.MethodGet, "/v1/mdmServers") == 0 {
		t.Error("the provider never listed MDM servers from the fake")
	}
}
