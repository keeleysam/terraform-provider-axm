// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package org_device_assigned_server

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestNormalizeDeadline(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr bool
	}{
		{name: "rfc3339_w_z", input: "2026-03-15T17:00:00Z", want: "2026-03-15T17:00:00.000Z"},
		{name: "rfc3339_with_offset", input: "2026-03-15T10:00:00-07:00", want: "2026-03-15T17:00:00.000Z"},
		{name: "already_ms", input: "2026-03-15T17:00:00.123Z", want: "2026-03-15T17:00:00.123Z"},
		{name: "invalid", input: "not-a-date", wantErr: true},
		{name: "empty", input: "", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := normalizeDeadline(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("expected %q, got %q", tt.want, got)
			}
		})
	}
}

func TestSameInstant(t *testing.T) {
	tests := []struct {
		apple      string
		configured types.String
		want       bool
	}{
		{"2026-03-15T17:00:00.000Z", types.StringValue("2026-03-15T10:00:00-07:00"), true},
		{"2026-03-15T17:00:00.000Z", types.StringValue("2026-03-15T17:00:00Z"), true},
		{"2026-03-15T17:00:00.000Z", types.StringValue("2026-03-15T17:00:01Z"), false},
		{"2026-03-15T17:00:00.000Z", types.StringNull(), false},
		{"2026-03-15T17:00:00.000Z", types.StringUnknown(), false},
		{"", types.StringValue("2026-03-15T17:00:00Z"), false},
		{"2026-03-15T17:00:00.000Z", types.StringValue("garbage"), false},
	}
	for _, tt := range tests {
		if got := sameInstant(tt.apple, tt.configured); got != tt.want {
			t.Errorf("sameInstant(%q, %s) = %v, want %v", tt.apple, tt.configured, got, tt.want)
		}
	}
}

func TestMigrationDeadlineValidator(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	v := migrationDeadlineValidator{now: func() time.Time { return now }}
	tests := []struct {
		name    string
		value   types.String
		wantErr string
	}{
		{name: "null", value: types.StringNull()},
		{name: "unknown", value: types.StringUnknown()},
		{name: "past", value: types.StringValue("2026-01-01T00:00:00Z")},
		{name: "exactly_90_days", value: types.StringValue(now.Add(90 * 24 * time.Hour).Format(time.RFC3339))},
		{name: "offset_within", value: types.StringValue("2027-02-01T09:00:00-05:00")},
		{name: "beyond_90_days", value: types.StringValue(now.Add(90*24*time.Hour + time.Second).Format(time.RFC3339)), wantErr: "at most 90 days"},
		{name: "not_rfc3339", value: types.StringValue("2027-01-01"), wantErr: "RFC 3339"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := &validator.StringResponse{}
			v.ValidateString(context.Background(), validator.StringRequest{Path: path.Root("mdm_migration_deadline"), ConfigValue: tt.value}, resp)
			if tt.wantErr == "" {
				if resp.Diagnostics.HasError() {
					t.Fatalf("unexpected error: %v", resp.Diagnostics)
				}
				return
			}
			if !resp.Diagnostics.HasError() {
				t.Fatalf("expected an error containing %q", tt.wantErr)
			}
			if d := resp.Diagnostics.Errors()[0]; !strings.Contains(d.Summary()+" "+d.Detail(), tt.wantErr) {
				t.Errorf("error %q / %q does not contain %q", d.Summary(), d.Detail(), tt.wantErr)
			}
		})
	}
}

func TestDeadlineWarning(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		planned string
		prior   string
		want    string
	}{
		{"future at create", "2027-01-15T17:00:00Z", "", ""},
		{"past at create", "2026-12-01T17:00:00Z", "", "MDM migration deadline is in the past"},
		{"now counts as past", "2026-12-09T12:00:00Z", "", "MDM migration deadline is in the past"},
		{"moved later", "2027-02-01T17:00:00Z", "2027-01-15T17:00:00Z", ""},
		{"moved earlier", "2027-01-10T17:00:00Z", "2027-01-15T17:00:00Z", "MDM migration deadline moved earlier"},
		{"moved earlier into the past", "2026-12-01T17:00:00Z", "2027-01-15T17:00:00Z", "MDM migration deadline is in the past"},
		{"same instant, other offset", "2027-01-15T12:00:00-05:00", "2027-01-15T17:00:00Z", ""},
		{"unparseable", "soon", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			summary, detail := deadlineWarning(tt.planned, tt.prior, now)
			if summary != tt.want {
				t.Fatalf("summary = %q, want %q", summary, tt.want)
			}
			if (summary == "") != (detail == "") {
				t.Fatalf("summary %q and detail %q must be both set or both empty", summary, detail)
			}
			if summary != "" && !strings.Contains(detail, tt.planned) {
				t.Fatalf("detail %q does not name the planned deadline", detail)
			}
		})
	}
}
