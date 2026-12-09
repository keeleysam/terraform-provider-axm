// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"strings"
	"sync"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// The summary and detail prefix of the framework diagnostic that writeOnlyActionsServer drops.
const (
	writeOnlyNotAllowedSummary      = "WriteOnly Attribute Not Allowed"
	writeOnlyNotAllowedDetailPrefix = "The resource contains a non-null value for WriteOnly attribute"
)

// protocol6Server is what the framework's protocol 6 server implements and tf6server looks for: the provider, list resource and action RPCs.
type protocol6Server interface {
	tfprotov6.ProviderServerWithListResource
	tfprotov6.ActionServer
}

/*
writeOnlyActionsServer works around terraform-plugin-framework issue 1334 (https://github.com/hashicorp/terraform-plugin-framework/issues/1334, open against v1.19.0): ValidateActionConfig always reports "WriteOnly Attribute Not Allowed" for a non-null write-only action attribute, because the framework hard-codes the write-only capability to false for every schema except resources. Terraform 1.14 accepts ephemeral values only in write-only attributes, so without this no action could take a password from an ephemeral value.

It drops that one diagnostic from ValidateActionConfig, and only when it points at an attribute the action's schema declares write-only (isSpuriousWriteOnlyDiagnostic); everything else passes through unchanged. Terraform core still enforces what write-only means for actions (ephemeral values are refused in other attributes). TestFrameworkStillRejectsWriteOnlyActionAttributes fails once the framework is fixed; then remove this.
*/
type writeOnlyActionsServer struct {
	protocol6Server

	schemasOnce sync.Once
	schemas     map[string]*tfprotov6.ActionSchema
}

// actionSchema returns the protocol schema of an action type, read once from the wrapped server, or nil when it is unavailable.
func (s *writeOnlyActionsServer) actionSchema(ctx context.Context, actionType string) *tfprotov6.Schema {
	s.schemasOnce.Do(func() {
		resp, err := s.protocol6Server.GetProviderSchema(ctx, &tfprotov6.GetProviderSchemaRequest{})
		if err == nil && resp != nil {
			s.schemas = resp.ActionSchemas
		}
	})
	if a := s.schemas[actionType]; a != nil {
		return a.Schema
	}
	return nil
}

func (s *writeOnlyActionsServer) ValidateActionConfig(ctx context.Context, req *tfprotov6.ValidateActionConfigRequest) (*tfprotov6.ValidateActionConfigResponse, error) {
	resp, err := s.protocol6Server.ValidateActionConfig(ctx, req)
	if resp == nil || len(resp.Diagnostics) == 0 {
		return resp, err
	}
	schema := s.actionSchema(ctx, req.ActionType)
	kept := make([]*tfprotov6.Diagnostic, 0, len(resp.Diagnostics))
	for _, d := range resp.Diagnostics {
		if !isSpuriousWriteOnlyDiagnostic(schema, d) {
			kept = append(kept, d)
		}
	}
	resp.Diagnostics = kept
	return resp, err
}

// isSpuriousWriteOnlyDiagnostic reports whether d is the framework's "WriteOnly Attribute Not Allowed" error (by summary and detail) attached to an attribute that schema declares write-only.
func isSpuriousWriteOnlyDiagnostic(schema *tfprotov6.Schema, d *tfprotov6.Diagnostic) bool {
	return d != nil &&
		d.Severity == tfprotov6.DiagnosticSeverityError &&
		d.Summary == writeOnlyNotAllowedSummary &&
		strings.HasPrefix(d.Detail, writeOnlyNotAllowedDetailPrefix) &&
		d.Attribute != nil &&
		isWriteOnlyAttribute(schema, d.Attribute)
}

// isWriteOnlyAttribute follows an attribute path through a schema's attributes, nested attributes and nested blocks, skipping collection element steps, and reports whether it ends at a write-only attribute.
func isWriteOnlyAttribute(schema *tfprotov6.Schema, p *tftypes.AttributePath) bool {
	if schema == nil || schema.Block == nil {
		return false
	}
	attrs, blocks := schema.Block.Attributes, schema.Block.BlockTypes
	steps := p.Steps()
	for i, step := range steps {
		name, ok := step.(tftypes.AttributeName)
		if !ok {
			continue
		}
		if a := findAttribute(attrs, string(name)); a != nil {
			if i == len(steps)-1 {
				return a.WriteOnly
			}
			if a.NestedType == nil {
				return false
			}
			attrs, blocks = a.NestedType.Attributes, nil
			continue
		}
		b := findBlock(blocks, string(name))
		if b == nil || b.Block == nil {
			return false
		}
		attrs, blocks = b.Block.Attributes, b.Block.BlockTypes
	}
	return false
}

func findAttribute(attrs []*tfprotov6.SchemaAttribute, name string) *tfprotov6.SchemaAttribute {
	for _, a := range attrs {
		if a.Name == name {
			return a
		}
	}
	return nil
}

func findBlock(blocks []*tfprotov6.SchemaNestedBlock, name string) *tfprotov6.SchemaNestedBlock {
	for _, b := range blocks {
		if b.TypeName == name {
			return b
		}
	}
	return nil
}

// NewProtocol6 returns a factory for the provider's protocol 6 server, which main, the provider tests and acctest serve. It is the framework's server with the write-only action workaround above.
func NewProtocol6(version string) func() tfprotov6.ProviderServer {
	return func() tfprotov6.ProviderServer {
		return &writeOnlyActionsServer{protocol6Server: providerserver.NewProtocol6(New(version)())().(protocol6Server)}
	}
}
