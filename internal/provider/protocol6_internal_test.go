// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// TestSpuriousWriteOnlyDiagnostic checks that only the framework's write-only diagnostic, on a write-only attribute of the action's schema, is recognized for dropping.
func TestSpuriousWriteOnlyDiagnostic(t *testing.T) {
	schema := &tfprotov6.Schema{Block: &tfprotov6.SchemaBlock{
		Attributes: []*tfprotov6.SchemaAttribute{
			{Name: "secret", Type: tftypes.String, Optional: true, WriteOnly: true},
			{Name: "plain", Type: tftypes.String, Optional: true},
			{Name: "nested", Optional: true, NestedType: &tfprotov6.SchemaObject{
				Nesting:    tfprotov6.SchemaObjectNestingModeList,
				Attributes: []*tfprotov6.SchemaAttribute{{Name: "inner_secret", Type: tftypes.String, Optional: true, WriteOnly: true}},
			}},
		},
		BlockTypes: []*tfprotov6.SchemaNestedBlock{{TypeName: "settings", Nesting: tfprotov6.SchemaNestedBlockNestingModeSingle, Block: &tfprotov6.SchemaBlock{
			Attributes: []*tfprotov6.SchemaAttribute{{Name: "block_secret", Type: tftypes.String, Optional: true, WriteOnly: true}},
		}}},
	}}
	diag := func(path *tftypes.AttributePath, mutate func(*tfprotov6.Diagnostic)) *tfprotov6.Diagnostic {
		d := &tfprotov6.Diagnostic{
			Severity:  tfprotov6.DiagnosticSeverityError,
			Summary:   "WriteOnly Attribute Not Allowed",
			Detail:    "The resource contains a non-null value for WriteOnly attribute x. Write-only attributes are only supported in Terraform 1.11 and later.",
			Attribute: path,
		}
		if mutate != nil {
			mutate(d)
		}
		return d
	}
	root := func(name string) *tftypes.AttributePath { return tftypes.NewAttributePath().WithAttributeName(name) }

	for _, tc := range []struct {
		name string
		d    *tfprotov6.Diagnostic
		drop bool
	}{
		{"write-only attribute", diag(root("secret"), nil), true},
		{"nested write-only attribute", diag(root("nested").WithElementKeyInt(0).WithAttributeName("inner_secret"), nil), true},
		{"write-only attribute in a block", diag(root("settings").WithAttributeName("block_secret"), nil), true},
		{"attribute that is not write-only", diag(root("plain"), nil), false},
		{"attribute not in the schema", diag(root("missing"), nil), false},
		{"nested object itself", diag(root("nested"), nil), false},
		{"no attribute path", diag(nil, nil), false},
		{"other summary", diag(root("secret"), func(d *tfprotov6.Diagnostic) { d.Summary = "Invalid Attribute Value" }), false},
		{"other detail", diag(root("secret"), func(d *tfprotov6.Diagnostic) { d.Detail = "Something else about secret." }), false},
		{"warning", diag(root("secret"), func(d *tfprotov6.Diagnostic) { d.Severity = tfprotov6.DiagnosticSeverityWarning }), false},
	} {
		if got := isSpuriousWriteOnlyDiagnostic(schema, tc.d); got != tc.drop {
			t.Errorf("%s: expected drop=%v, got %v", tc.name, tc.drop, got)
		}
	}
	if isSpuriousWriteOnlyDiagnostic(nil, diag(root("secret"), nil)) {
		t.Error("without a schema nothing may be dropped")
	}
}
