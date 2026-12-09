// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
)

// writeOnlyNotAllowedSummary is the summary of the framework diagnostic that writeOnlyActionsServer drops.
const writeOnlyNotAllowedSummary = "WriteOnly Attribute Not Allowed"

// protocol6Server is what the framework's protocol 6 server implements and tf6server looks for: the provider, list resource and action RPCs.
type protocol6Server interface {
	tfprotov6.ProviderServerWithListResource
	tfprotov6.ActionServer
}

/*
writeOnlyActionsServer works around terraform-plugin-framework issue 1334 (https://github.com/hashicorp/terraform-plugin-framework/issues/1334, open against v1.19.0): ValidateActionConfig always reports "WriteOnly Attribute Not Allowed" for a non-null write-only action attribute, because the framework hard-codes the write-only capability to false for every schema except resources. Terraform 1.14 accepts ephemeral values only in write-only attributes, so without this no action could take a password from an ephemeral value.

It drops that one diagnostic from ValidateActionConfig and passes everything else through unchanged. Terraform core still enforces what write-only means for actions (ephemeral values are refused in other attributes and never stored in plans). Remove it once the framework sets the capability for actions.
*/
type writeOnlyActionsServer struct {
	protocol6Server
}

func (s writeOnlyActionsServer) ValidateActionConfig(ctx context.Context, req *tfprotov6.ValidateActionConfigRequest) (*tfprotov6.ValidateActionConfigResponse, error) {
	resp, err := s.protocol6Server.ValidateActionConfig(ctx, req)
	if resp == nil {
		return resp, err
	}
	kept := resp.Diagnostics[:0]
	for _, d := range resp.Diagnostics {
		if d.Severity == tfprotov6.DiagnosticSeverityError && d.Summary == writeOnlyNotAllowedSummary {
			continue
		}
		kept = append(kept, d)
	}
	resp.Diagnostics = kept
	return resp, err
}

// NewProtocol6 returns a factory for the provider's protocol 6 server, which main, the provider tests and acctest serve. It is the framework's server with the write-only action workaround above.
func NewProtocol6(version string) func() tfprotov6.ProviderServer {
	return func() tfprotov6.ProviderServer {
		return writeOnlyActionsServer{providerserver.NewProtocol6(New(version)())().(protocol6Server)}
	}
}
