// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package org_devices

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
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

// The values Apple documents for each enum filter at https://developer.apple.com/documentation/applebusinessapi/get-org-devices.
var (
	productFamilies     = []string{"Mac", "iPhone", "iPad", "iPod", "AppleTV", "Watch", "Vision"}
	purchaseSourceTypes = []string{"APPLE", "RESELLER", "MANUALLY_ADDED"}
	deviceStatuses      = []string{"ASSIGNED", "UNASSIGNED"}
)

// dateRangeModel is a range filter on a date-time attribute. The operators are Apple's GT, GTE, LT and LTE.
type dateRangeModel struct {
	GT  types.String `tfsdk:"gt"`
	GTE types.String `tfsdk:"gte"`
	LT  types.String `tfsdk:"lt"`
	LTE types.String `tfsdk:"lte"`
}

func dateRangeAttribute(description string) schema.SingleNestedAttribute {
	bound := func(operator string) schema.StringAttribute {
		return schema.StringAttribute{
			Optional:    true,
			Description: operator,
			Validators:  []validator.String{rfc3339Validator{}},
		}
	}
	return schema.SingleNestedAttribute{
		Optional:    true,
		Description: description + " At least one bound is required. Bounds are RFC 3339 timestamps such as 2025-01-01T00:00:00Z.",
		Attributes: map[string]schema.Attribute{
			"gt":  bound("Match devices after this date and time (exclusive)."),
			"gte": bound("Match devices at or after this date and time (inclusive)."),
			"lt":  bound("Match devices before this date and time (exclusive)."),
			"lte": bound("Match devices at or before this date and time (inclusive)."),
		},
		Validators: []validator.Object{atLeastOneBoundValidator{}},
	}
}

// valueFilterAttribute is a filter that takes several values, which Apple matches with OR. An empty set or an empty element is an error: it would otherwise match every device. allowed, when set, restricts the elements to Apple's documented values.
func valueFilterAttribute(description string, allowed []string) schema.SetAttribute {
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

// toStrings reads a set-of-strings filter attribute, which is null when the filter is not configured.
func toStrings(ctx context.Context, set types.Set) ([]string, diag.Diagnostics) {
	if set.IsNull() || set.IsUnknown() {
		return nil, nil
	}
	var values []string
	diags := set.ElementsAs(ctx, &values, false)
	return values, diags
}

// toDateTimeRange reads a range filter attribute, which is null when the range is not configured.
func toDateTimeRange(ctx context.Context, obj types.Object) (client.DateTimeRange, diag.Diagnostics) {
	if obj.IsNull() || obj.IsUnknown() {
		return client.DateTimeRange{}, nil
	}
	var m dateRangeModel
	diags := obj.As(ctx, &m, basetypes.ObjectAsOptions{})
	return client.DateTimeRange{GT: m.GT.ValueString(), GTE: m.GTE.ValueString(), LT: m.LT.ValueString(), LTE: m.LTE.ValueString()}, diags
}

// filterID is a stable identifier for a set of filter values: the SHA-256 of the sorted query parameters, so the same filters always give the same id.
func filterID(f client.OrgDeviceFilter) string {
	sum := sha256.Sum256([]byte(f.QueryParams().Encode()))
	return hex.EncodeToString(sum[:])
}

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
	resp.Diagnostics.AddAttributeError(req.Path, "Empty date range", "A date range filter needs at least one of gt, gte, lt or lte.")
}
