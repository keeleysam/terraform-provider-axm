// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestResolveRequestsPerSecond(t *testing.T) {
	tests := []struct {
		name       string
		configured types.Float64
		env        string
		want       float64
		wantErr    bool
	}{
		{name: "default", configured: types.Float64Null(), want: 10},
		{name: "unknown_uses_default", configured: types.Float64Unknown(), want: 10},
		{name: "configured", configured: types.Float64Value(2.5), env: "50", want: 2.5},
		{name: "env", configured: types.Float64Null(), env: "1000", want: 1000},
		{name: "configured_zero", configured: types.Float64Value(0), wantErr: true},
		{name: "configured_negative", configured: types.Float64Value(-1), wantErr: true},
		{name: "env_invalid", configured: types.Float64Null(), env: "fast", wantErr: true},
		{name: "env_zero", configured: types.Float64Null(), env: "0", wantErr: true},
		{name: "env_nan", configured: types.Float64Null(), env: "NaN", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(envMaxRequestsPerSecond, tt.env)
			got, err := resolveRequestsPerSecond(tt.configured)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected an error, got %v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}
