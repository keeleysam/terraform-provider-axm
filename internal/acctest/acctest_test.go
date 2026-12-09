// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package acctest_test

import (
	"context"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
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

// countingProvider counts ConfigureProvider calls. Terraform configures the provider once per command that needs it (plan, apply, refresh, destroy), and the client, with its in-memory token, lives from one configure to the next, so configures stand in for provider processes in a real install.
type countingProvider struct {
	tfprotov6.ProviderServer
	configures *atomic.Int32
}

func (p countingProvider) ConfigureProvider(ctx context.Context, req *tfprotov6.ConfigureProviderRequest) (*tfprotov6.ConfigureProviderResponse, error) {
	p.configures.Add(1)
	return p.ProviderServer.ConfigureProvider(ctx, req)
}

/*
TestOneTokenPerProviderRun records how many tokens a Terraform apply fetches from the fake, so a change that multiplies token requests shows up here.

Apple's token endpoint rate limits an API account after about 20 tokens in 5 minutes and every provider instance fetches its own token, so the number of token requests must not exceed the number of times Terraform configured the provider. The harness serves the provider in one test process and Terraform reattaches to it for every command, so a configure is the closest observable to a provider process starting.
*/
func TestOneTokenPerProviderRun(t *testing.T) {
	s := fakeapple.New(t)
	s.AddMdmServer("fleet")
	acctest.UseFake(t, s)

	var configures atomic.Int32
	factories := map[string]func() (tfprotov6.ProviderServer, error){
		"axm": func() (tfprotov6.ProviderServer, error) {
			server, err := acctest.ProviderFactories["axm"]()
			if err != nil {
				return nil, err
			}
			return countingProvider{ProviderServer: server, configures: &configures}, nil
		},
	}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{{
			Config: `data "axm_device_management_services" "all" {}`,
			Check:  resource.TestCheckResourceAttr("data.axm_device_management_services.all", "servers.#", "1"),
		}},
	})

	tokens, configured := s.TokenRequests(), int(configures.Load())
	t.Logf("token requests for one apply of a data source: %d, provider configures: %d", tokens, configured)
	if tokens < 1 {
		t.Fatal("the provider never fetched a token")
	}
	if tokens > configured {
		t.Errorf("fetched %d tokens in %d provider configures, want at most one per configure", tokens, configured)
	}
}
