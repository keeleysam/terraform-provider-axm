// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package organizational_units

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

var _ datasource.DataSource = &OrganizationalUnitsDataSource{}

func NewOrganizationalUnitsDataSource() datasource.DataSource {
	return &OrganizationalUnitsDataSource{}
}

type OrganizationalUnitsDataSource struct {
	client *client.Client
}

type OrganizationalUnitsDataSourceModel struct {
	ID                  types.String              `tfsdk:"id"`
	Timeouts            timeouts.Value            `tfsdk:"timeouts"`
	OrganizationalUnits []OrganizationalUnitModel `tfsdk:"organizational_units"`
}

type OrganizationalUnitModel struct {
	ID              types.String `tfsdk:"id"`
	Type            types.String `tfsdk:"type"`
	Name            types.String `tfsdk:"name"`
	Description     types.String `tfsdk:"description"`
	CreatedDateTime types.String `tfsdk:"created_date_time"`
	UpdatedDateTime types.String `tfsdk:"updated_date_time"`
}

func (d *OrganizationalUnitsDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_organizational_units"
}

func (d *OrganizationalUnitsDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Lists the organizational units, which Apple Business calls locations. The API can only read them: they are created, renamed and deleted in Apple Business. The list has no user IDs; read one unit with `axm_organizational_unit` for those. Requires `scope = \"business.api\"` (Apple Business only).",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "A fixed value for this data source, the same on every read.",
				Computed:    true,
			},
			"timeouts": common.DataSourceTimeouts(ctx),
			"organizational_units": schema.ListNestedAttribute{
				Description: "The organizational units, in the order Apple returns them.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							Computed:    true,
							Description: "The organizational unit's ID in the Apple Business API, a UUID. This is not the number in the unit's Apple Business web address (`.../organizationalunits/<number>`), which is the Apps and Books location ID: Apple answers 404 for that number, and no API maps one to the other, so match a unit by name once (see `axm_organizational_units`) and keep its ID in your configuration.",
						},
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
					},
				},
			},
		},
	}
}

func (d *OrganizationalUnitsDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	c, diags := common.ConfigureClient(req.ProviderData, "Data Source")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if c != nil && !common.RequireBusinessScope(c, &resp.Diagnostics, "axm_organizational_units data source") {
		return
	}
	d.client = c
}

func (d *OrganizationalUnitsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data OrganizationalUnitsDataSourceModel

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

	ous, err := d.client.GetOrganizationalUnits(readCtx, nil)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read organizational units", err.Error())
		return
	}

	data.OrganizationalUnits = make([]OrganizationalUnitModel, 0, len(ous))
	for _, ou := range ous {
		data.OrganizationalUnits = append(data.OrganizationalUnits, OrganizationalUnitModel{
			ID:              types.StringValue(ou.ID),
			Type:            types.StringValue(ou.Type),
			Name:            types.StringValue(ou.Attributes.Name),
			Description:     types.StringPointerValue(common.StringPointerOrNil(ou.Attributes.Description)),
			CreatedDateTime: types.StringPointerValue(common.StringPointerOrNil(ou.Attributes.CreatedDateTime)),
			UpdatedDateTime: types.StringPointerValue(common.StringPointerOrNil(ou.Attributes.UpdatedDateTime)),
		})
	}

	data.ID = types.StringValue(common.DataSourceID("axm_organizational_units", nil))

	tflog.Debug(ctx, "Read organizational units", map[string]any{
		"organizational_unit_count": len(data.OrganizationalUnits),
	})

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
