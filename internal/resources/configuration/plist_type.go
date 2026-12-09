// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package configuration

import (
	"context"
	"fmt"
	"reflect"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"howett.net/plist"
)

var (
	_ basetypes.StringTypable                    = plistType{}
	_ basetypes.StringValuableWithSemanticEquals = plistValue{}
)

// plistType is a string type for property list documents such as configuration profiles. Two values are semantically equal when both decode as XML or binary property lists with the same contents, so Apple returning the profile with different whitespace, key order or header is not reported as drift.
//
// Values that do not decode as a property list only equal themselves exactly.
type plistType struct {
	basetypes.StringType
}

func (t plistType) Equal(o attr.Type) bool {
	other, ok := o.(plistType)
	if !ok {
		return false
	}
	return t.StringType.Equal(other.StringType)
}

func (t plistType) String() string {
	return "configuration.plistType"
}

func (t plistType) ValueFromString(ctx context.Context, in basetypes.StringValue) (basetypes.StringValuable, diag.Diagnostics) {
	return plistValue{StringValue: in}, nil
}

func (t plistType) ValueFromTerraform(ctx context.Context, in tftypes.Value) (attr.Value, error) {
	attrValue, err := t.StringType.ValueFromTerraform(ctx, in)
	if err != nil {
		return nil, err
	}
	stringValue, ok := attrValue.(basetypes.StringValue)
	if !ok {
		return nil, fmt.Errorf("unexpected value type %T", attrValue)
	}
	return plistValue{StringValue: stringValue}, nil
}

func (t plistType) ValueType(ctx context.Context) attr.Value {
	return plistValue{}
}

// plistValue is a value of plistType.
type plistValue struct {
	basetypes.StringValue
}

func newPlistValue(s string) plistValue {
	return plistValue{StringValue: basetypes.NewStringValue(s)}
}

func plistNull() plistValue {
	return plistValue{StringValue: basetypes.NewStringNull()}
}

func (v plistValue) Equal(o attr.Value) bool {
	other, ok := o.(plistValue)
	if !ok {
		return false
	}
	return v.StringValue.Equal(other.StringValue)
}

func (v plistValue) Type(ctx context.Context) attr.Type {
	return plistType{}
}

// StringSemanticEquals reports whether v and newValuable hold the same property list.
func (v plistValue) StringSemanticEquals(ctx context.Context, newValuable basetypes.StringValuable) (bool, diag.Diagnostics) {
	var diags diag.Diagnostics
	newValue, ok := newValuable.(plistValue)
	if !ok {
		diags.AddError("Semantic Equality Check Error", fmt.Sprintf("Expected a property list value, got %T. This is always an error in the provider.", newValuable))
		return false, diags
	}
	return plistEqual(v.ValueString(), newValue.ValueString()), diags
}

// plistEqual reports whether a and b are identical or decode to the same XML or binary property list.
func plistEqual(a, b string) bool {
	if a == b {
		return true
	}
	av, ok := decodePlist(a)
	if !ok {
		return false
	}
	bv, ok := decodePlist(b)
	if !ok {
		return false
	}
	return reflect.DeepEqual(av, bv)
}

// decodePlist decodes s as an XML or binary property list. Text (OpenStep) property lists are refused because almost any string parses as one.
func decodePlist(s string) (any, bool) {
	var v any
	format, err := plist.Unmarshal([]byte(s), &v)
	if err != nil || (format != plist.XMLFormat && format != plist.BinaryFormat) {
		return nil, false
	}
	return v, true
}

// keepEquivalentPlist is a plan modifier that plans the prior state value when the configured profile is the same property list, so a profile Apple stored reformatted (after an import or a 1.x upgrade) does not plan an update. Terraform accepts a planned value equal to prior state for a non-computed attribute.
type keepEquivalentPlist struct{}

var _ planmodifier.String = keepEquivalentPlist{}

func (m keepEquivalentPlist) Description(ctx context.Context) string {
	return "Keeps the prior value when the configured property list has the same contents."
}

func (m keepEquivalentPlist) MarkdownDescription(ctx context.Context) string {
	return m.Description(ctx)
}

func (m keepEquivalentPlist) PlanModifyString(ctx context.Context, req planmodifier.StringRequest, resp *planmodifier.StringResponse) {
	if req.StateValue.IsNull() || req.StateValue.IsUnknown() || req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if plistEqual(req.StateValue.ValueString(), req.ConfigValue.ValueString()) {
		resp.PlanValue = req.StateValue
	}
}
