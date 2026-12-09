// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package blueprint

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// blueprintModelV0 is the 1.x state of axm_blueprint (schema version 0), where the six relationship sets were Optional and Computed and devices were device_ids.
type blueprintModelV0 struct {
	ID                  types.String   `tfsdk:"id"`
	Name                types.String   `tfsdk:"name"`
	Description         types.String   `tfsdk:"description"`
	Status              types.String   `tfsdk:"status"`
	AppLicenseDeficient types.Bool     `tfsdk:"app_license_deficient"`
	CreatedDateTime     types.String   `tfsdk:"created_date_time"`
	UpdatedDateTime     types.String   `tfsdk:"updated_date_time"`
	AppIDs              types.Set      `tfsdk:"app_ids"`
	ConfigurationIDs    types.Set      `tfsdk:"configuration_ids"`
	PackageIDs          types.Set      `tfsdk:"package_ids"`
	DeviceIDs           types.Set      `tfsdk:"device_ids"`
	UserIDs             types.Set      `tfsdk:"user_ids"`
	UserGroupIDs        types.Set      `tfsdk:"user_group_ids"`
	Timeouts            timeouts.Value `tfsdk:"timeouts"`
}

func blueprintSchemaV0(ctx context.Context) *schema.Schema {
	set := func() schema.SetAttribute {
		return schema.SetAttribute{ElementType: types.StringType, Optional: true, Computed: true}
	}
	return &schema.Schema{
		Attributes: map[string]schema.Attribute{
			"id":                    schema.StringAttribute{Computed: true},
			"name":                  schema.StringAttribute{Required: true},
			"description":           schema.StringAttribute{Optional: true},
			"status":                schema.StringAttribute{Computed: true},
			"app_license_deficient": schema.BoolAttribute{Computed: true},
			"created_date_time":     schema.StringAttribute{Computed: true},
			"updated_date_time":     schema.StringAttribute{Computed: true},
			"app_ids":               set(),
			"configuration_ids":     set(),
			"package_ids":           set(),
			"device_ids":            set(),
			"user_ids":              set(),
			"user_group_ids":        set(),
			"timeouts": timeouts.Attributes(ctx, timeouts.Opts{
				Create: true,
				Read:   true,
				Update: true,
				Delete: true,
			}),
		},
	}
}

/*
UpgradeState moves 1.x state to schema version 1: device_ids becomes org_device_ids, and every relationship set with members is kept, while empty or null sets become null (not managed).

1.x state does not say which sets were written in config, because the sets were computed. Keeping the non-empty ones is safe: a set that is not in config plans to null and Update sends nothing for it, so the first plan after upgrading only drops it from state.
*/
func (r *BlueprintResource) UpgradeState(ctx context.Context) map[int64]resource.StateUpgrader {
	return map[int64]resource.StateUpgrader{
		0: {
			PriorSchema: blueprintSchemaV0(ctx),
			StateUpgrader: func(ctx context.Context, req resource.UpgradeStateRequest, resp *resource.UpgradeStateResponse) {
				var old blueprintModelV0
				resp.Diagnostics.Append(req.State.Get(ctx, &old)...)
				if resp.Diagnostics.HasError() {
					return
				}
				state := BlueprintModel{
					ID:                  old.ID,
					Name:                old.Name,
					Description:         old.Description,
					Status:              old.Status,
					AppLicenseDeficient: old.AppLicenseDeficient,
					CreatedDateTime:     old.CreatedDateTime,
					UpdatedDateTime:     old.UpdatedDateTime,
					AppIDs:              nonEmptyOrNull(old.AppIDs),
					ConfigurationIDs:    nonEmptyOrNull(old.ConfigurationIDs),
					PackageIDs:          nonEmptyOrNull(old.PackageIDs),
					OrgDeviceIDs:        nonEmptyOrNull(old.DeviceIDs),
					UserIDs:             nonEmptyOrNull(old.UserIDs),
					UserGroupIDs:        nonEmptyOrNull(old.UserGroupIDs),
					Timeouts:            ensureBlueprintTimeouts(old.Timeouts),
				}
				resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
			},
		},
	}
}

func nonEmptyOrNull(s types.Set) types.Set {
	if s.IsNull() || s.IsUnknown() || len(s.Elements()) == 0 {
		return types.SetNull(types.StringType)
	}
	return s
}
