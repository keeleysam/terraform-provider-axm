// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package common

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"strconv"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"

	"github.com/neilmartin83/terraform-provider-axm/internal/client"
)

/*
Helpers shared by the data sources that filter a list endpoint (axm_org_devices, axm_mdm_devices).

A value filter is a set of strings that the client sends as one sorted, comma-joined query parameter. A range filter is an object with the bounds gt, gte, lt and lte, which are Apple's upper-case GT, GTE, LT and LTE operators.
*/

// RangeModel is a range filter whose bounds are strings: date-times and versions.
type RangeModel struct {
	GT  types.String `tfsdk:"gt"`
	GTE types.String `tfsdk:"gte"`
	LT  types.String `tfsdk:"lt"`
	LTE types.String `tfsdk:"lte"`
}

// Int64RangeModel is a range filter whose bounds are integers.
type Int64RangeModel struct {
	GT  types.Int64 `tfsdk:"gt"`
	GTE types.Int64 `tfsdk:"gte"`
	LT  types.Int64 `tfsdk:"lt"`
	LTE types.Int64 `tfsdk:"lte"`
}

func rangeAttribute(attrs map[string]schema.Attribute, description, boundKind string) schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Optional:    true,
		Description: description + " At least one bound is required. " + boundKind,
		Attributes:  attrs,
		Validators:  []validator.Object{atLeastOneBoundValidator{}},
	}
}

// rangeBoundDescriptions describes each bound, with noun naming what is compared: "date and time" or "value".
func rangeBoundDescriptions(noun string) map[string]string {
	return map[string]string{
		"gt":  "Match devices after this " + noun + " (exclusive).",
		"gte": "Match devices at or after this " + noun + " (inclusive).",
		"lt":  "Match devices before this " + noun + " (exclusive).",
		"lte": "Match devices at or before this " + noun + " (inclusive).",
	}
}

// DateRangeAttribute is a range filter on a date-time attribute, with RFC 3339 bounds.
func DateRangeAttribute(description string) schema.SingleNestedAttribute {
	attrs := map[string]schema.Attribute{}
	for name, text := range rangeBoundDescriptions("date and time") {
		attrs[name] = schema.StringAttribute{Optional: true, Description: text, Validators: []validator.String{rfc3339Validator{}}}
	}
	return rangeAttribute(attrs, description, "Bounds are RFC 3339 timestamps such as 2025-01-01T00:00:00Z.")
}

// StringRangeAttribute is a range filter whose bounds are free strings such as dotted versions.
func StringRangeAttribute(description string) schema.SingleNestedAttribute {
	attrs := map[string]schema.Attribute{}
	for name, text := range rangeBoundDescriptions("value") {
		attrs[name] = schema.StringAttribute{Optional: true, Description: text, Validators: []validator.String{stringvalidator.LengthAtLeast(1)}}
	}
	return rangeAttribute(attrs, description, "Bounds are sent to Apple as they are.")
}

// Int64RangeAttribute is a range filter on an integer attribute.
func Int64RangeAttribute(description string) schema.SingleNestedAttribute {
	attrs := map[string]schema.Attribute{}
	for name, text := range rangeBoundDescriptions("value") {
		attrs[name] = schema.Int64Attribute{Optional: true, Description: text}
	}
	return rangeAttribute(attrs, description, "Bounds are whole numbers.")
}

// ValueFilterAttribute is a filter that takes several values, which Apple matches with OR. An empty set or an empty element is an error: it would otherwise match every device. allowed, when set, restricts the elements to Apple's documented values.
func ValueFilterAttribute(description string, allowed []string) schema.SetAttribute {
	elementValidators := []validator.String{stringvalidator.LengthAtLeast(1)}
	if allowed != nil {
		elementValidators = append(elementValidators, stringvalidator.OneOf(allowed...))
	}
	return schema.SetAttribute{
		Optional:    true,
		ElementType: types.StringType,
		Description: description,
		Validators: []validator.Set{
			setvalidator.SizeAtLeast(1),
			setvalidator.ValueStringsAre(elementValidators...),
		},
	}
}

// StringFilterAttribute is a filter that takes one value, sent to Apple as it is. An empty string is an error: it would otherwise match every device. allowed, when set, restricts the value to Apple's documented values.
func StringFilterAttribute(description string, allowed []string) schema.StringAttribute {
	validators := []validator.String{stringvalidator.LengthAtLeast(1)}
	if allowed != nil {
		validators = append(validators, stringvalidator.OneOf(allowed...))
	}
	return schema.StringAttribute{Optional: true, Description: description, Validators: validators}
}

// ToStrings reads a set-of-strings filter attribute, which is null when the filter is not configured.
func ToStrings(ctx context.Context, set types.Set) ([]string, diag.Diagnostics) {
	if set.IsNull() || set.IsUnknown() {
		return nil, nil
	}
	var values []string
	diags := set.ElementsAs(ctx, &values, false)
	return values, diags
}

// ToRange reads a string-bounded range filter attribute, which is null when the range is not configured.
func ToRange(ctx context.Context, obj types.Object) (client.Range, diag.Diagnostics) {
	if obj.IsNull() || obj.IsUnknown() {
		return client.Range{}, nil
	}
	var m RangeModel
	diags := obj.As(ctx, &m, basetypes.ObjectAsOptions{})
	return client.Range{GT: m.GT.ValueString(), GTE: m.GTE.ValueString(), LT: m.LT.ValueString(), LTE: m.LTE.ValueString()}, diags
}

// ToInt64Range reads an integer-bounded range filter attribute, which is null when the range is not configured.
func ToInt64Range(ctx context.Context, obj types.Object) (client.Range, diag.Diagnostics) {
	if obj.IsNull() || obj.IsUnknown() {
		return client.Range{}, nil
	}
	var m Int64RangeModel
	diags := obj.As(ctx, &m, basetypes.ObjectAsOptions{})
	bound := func(v types.Int64) string {
		if v.IsNull() || v.IsUnknown() {
			return ""
		}
		return strconv.FormatInt(v.ValueInt64(), 10)
	}
	return client.Range{GT: bound(m.GT), GTE: bound(m.GTE), LT: bound(m.LT), LTE: bound(m.LTE)}, diags
}

// FilterID is a stable identifier for a set of filter values: the SHA-256 of the sorted query parameters, so the same filters always give the same id.
func FilterID(params url.Values) string {
	sum := sha256.Sum256([]byte(params.Encode()))
	return hex.EncodeToString(sum[:])
}

// RFC3339Validator rejects strings that are not RFC 3339 timestamps, for filters that take a single date-time rather than a range.
func RFC3339Validator() validator.String { return rfc3339Validator{} }

// rfc3339Validator rejects strings that are not RFC 3339 timestamps.
type rfc3339Validator struct{}

func (rfc3339Validator) Description(context.Context) string {
	return "value must be an RFC 3339 timestamp such as 2025-01-01T00:00:00Z"
}

func (v rfc3339Validator) MarkdownDescription(ctx context.Context) string { return v.Description(ctx) }

func (rfc3339Validator) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	if _, err := time.Parse(time.RFC3339, req.ConfigValue.ValueString()); err != nil {
		resp.Diagnostics.AddAttributeError(req.Path, "Invalid RFC 3339 timestamp", fmt.Sprintf("%q is not a valid RFC 3339 timestamp, for example 2025-01-01T00:00:00Z: %v", req.ConfigValue.ValueString(), err))
	}
}

// atLeastOneBoundValidator rejects a range filter that sets none of gt, gte, lt and lte.
type atLeastOneBoundValidator struct{}

func (atLeastOneBoundValidator) Description(context.Context) string {
	return "at least one of gt, gte, lt or lte must be set"
}

func (v atLeastOneBoundValidator) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (atLeastOneBoundValidator) ValidateObject(_ context.Context, req validator.ObjectRequest, resp *validator.ObjectResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() {
		return
	}
	for _, v := range req.ConfigValue.Attributes() {
		if !v.IsNull() {
			return
		}
	}
	resp.Diagnostics.AddAttributeError(req.Path, "Empty range", "A range filter needs at least one of gt, gte, lt or lte.")
}
