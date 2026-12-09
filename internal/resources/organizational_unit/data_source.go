// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package organizational_unit

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/neilmartin83/terraform-provider-axm/internal/client"
	"github.com/neilmartin83/terraform-provider-axm/internal/common"
)

var _ datasource.DataSource = &OrganizationalUnitDataSource{}

func NewOrganizationalUnitDataSource() datasource.DataSource {
	return &OrganizationalUnitDataSource{}
}

type OrganizationalUnitDataSource struct {
	client *client.Client
}

type OrganizationalUnitDataSourceModel struct {
	ID              types.String   `tfsdk:"id"`
	Timeouts        timeouts.Value `tfsdk:"timeouts"`
	Type            types.String   `tfsdk:"type"`
	Name            types.String   `tfsdk:"name"`
	Description     types.String   `tfsdk:"description"`
	CreatedDateTime types.String   `tfsdk:"created_date_time"`
	UpdatedDateTime types.String   `tfsdk:"updated_date_time"`
	UserIDs         []types.String `tfsdk:"user_ids"`
}

func (d *OrganizationalUnitDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_organizational_unit"
}

func (d *OrganizationalUnitDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Fetches one organizational unit by ID, with the IDs of its users. Organizational units are what Apple Business calls locations. The API can only read them: they are created, renamed and deleted in Apple Business, and renames are not recorded in the audit log. Requires `scope = \"business.api\"` (Apple Business only).",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Required:    true,
				Description: "The organizational unit's ID in the Apple Business API, a UUID. This is not the number in the unit's Apple Business web address (`.../organizationalunits/<number>`), which is the Apps and Books location ID: Apple answers 404 for that number, and no API maps one to the other, so match a unit by name once (see `axm_organizational_units`) and keep its ID in your configuration.",
			},
			"timeouts": common.DataSourceTimeouts(ctx),
			"type": schema.StringAttribute{
				Computed:    true,
				Description: "The resource type. Always `organizationalUnits`.",
			},
			"name": schema.StringAttribute{
				Computed:    true,
				Description: "The name of the organizational unit.",
			},
			"description": schema.StringAttribute{
				Computed:    true,
				Description: "The organizational unit's description, if it has one.",
			},
			"created_date_time": schema.StringAttribute{
				Computed:    true,
				Description: "When the organizational unit was created. Unlike MDM server timestamps, this was checked to be true UTC.",
			},
			"updated_date_time": schema.StringAttribute{
				Computed:    true,
				Description: "When the organizational unit was last changed, for example renamed. Expected to be true UTC like `created_date_time`, but only `created_date_time` was checked.",
			},
			"user_ids": schema.ListAttribute{
				ElementType: types.StringType,
				Computed:    true,
				Description: "The IDs of the organizational unit's users (`axm_user` IDs). The order is not significant.",
			},
		},
	}
}

func (d *OrganizationalUnitDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	c, diags := common.ConfigureClient(req.ProviderData, "Data Source")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if c != nil && !common.RequireBusinessScope(c, &resp.Diagnostics, "axm_organizational_unit data source") {
		return
	}
	d.client = c
}

func (d *OrganizationalUnitDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data OrganizationalUnitDataSourceModel

	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	readCtx, cancel, timeoutDiags := common.ResolveReadTimeout(ctx, data.Timeouts, common.DefaultReadTimeout)
	resp.Diagnostics.Append(timeoutDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	defer cancel()

	ou, err := d.client.GetOrganizationalUnit(readCtx, data.ID.ValueString(), nil)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read organizational unit", err.Error())
		return
	}

	userIDs, err := d.client.GetOrganizationalUnitUserIDs(readCtx, data.ID.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Unable to read organizational unit users", err.Error())
		return
	}

	data.Type = types.StringValue(ou.Type)
	data.Name = types.StringValue(ou.Attributes.Name)
	data.Description = types.StringPointerValue(common.StringPointerOrNil(ou.Attributes.Description))
	data.CreatedDateTime = types.StringPointerValue(common.StringPointerOrNil(ou.Attributes.CreatedDateTime))
	data.UpdatedDateTime = types.StringPointerValue(common.StringPointerOrNil(ou.Attributes.UpdatedDateTime))
	data.UserIDs = common.StringsToTypesStrings(userIDs)

	tflog.Debug(ctx, "Read organizational unit", map[string]any{
		"organizational_unit_id": data.ID.ValueString(),
	})

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
