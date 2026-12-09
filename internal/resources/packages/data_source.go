// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package packages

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

var _ datasource.DataSource = &PackagesDataSource{}

// NewPackagesDataSource returns a new data source for all packages.
func NewPackagesDataSource() datasource.DataSource {
	return &PackagesDataSource{}
}

// PackagesDataSource defines the data source implementation.
type PackagesDataSource struct {
	client *client.Client
}

// PackagesDataSourceModel describes the data source data model.
type PackagesDataSourceModel struct {
	ID       types.String   `tfsdk:"id"`
	Timeouts timeouts.Value `tfsdk:"timeouts"`
	Packages []PackageModel `tfsdk:"packages"`
}

// PackageModel describes a package.
type PackageModel struct {
	ID              types.String   `tfsdk:"id"`
	Type            types.String   `tfsdk:"type"`
	Name            types.String   `tfsdk:"name"`
	URL             types.String   `tfsdk:"url"`
	Hash            types.String   `tfsdk:"hash"`
	BundleIDs       []types.String `tfsdk:"bundle_ids"`
	Description     types.String   `tfsdk:"description"`
	Version         types.String   `tfsdk:"version"`
	CreatedDateTime types.String   `tfsdk:"created_date_time"`
	UpdatedDateTime types.String   `tfsdk:"updated_date_time"`
}

func (d *PackagesDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_packages"
}

func (d *PackagesDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Lists the packages (installer packages that blueprints can deploy) in Apple Business. Requires `scope = \"business.api\"` (Apple Business only).",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "A fixed value for this data source, the same on every read.",
				Computed:    true,
			},
			"timeouts": common.DataSourceTimeouts(ctx),
			"packages": schema.ListNestedAttribute{
				Description: "The packages, in the order Apple returns them.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							Computed:    true,
							Description: "The package's ID, assigned by Apple.",
						},
						"type": schema.StringAttribute{
							Computed:    true,
							Description: "The resource type. Always `packages`.",
						},
						"name": schema.StringAttribute{
							Computed:    true,
							Description: "The package name.",
						},
						"url": schema.StringAttribute{
							Computed:    true,
							Description: "The HTTPS URL to download the package.",
						},
						"hash": schema.StringAttribute{
							Computed:    true,
							Description: "The hash of the package file as a hex string. Apple does not name the hash algorithm.",
						},
						"bundle_ids": schema.ListAttribute{
							ElementType: types.StringType,
							Computed:    true,
							Description: "The bundle identifiers of the apps in the package.",
						},
						"description": schema.StringAttribute{
							Computed:    true,
							Description: "The package description.",
						},
						"version": schema.StringAttribute{
							Computed:    true,
							Description: "The package version.",
						},
						"created_date_time": schema.StringAttribute{
							Computed:    true,
							Description: "When the package was created.",
						},
						"updated_date_time": schema.StringAttribute{
							Computed:    true,
							Description: "When the package was last updated.",
						},
					},
				},
			},
		},
	}
}

func (d *PackagesDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	c, diags := common.ConfigureClient(req.ProviderData, "Data Source")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if c != nil && !common.RequireBusinessScope(c, &resp.Diagnostics, "axm_packages data source") {
		return
	}
	d.client = c
}

func (d *PackagesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data PackagesDataSourceModel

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

	packages, err := d.client.GetPackages(readCtx, nil)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read packages", err.Error())
		return
	}

	data.Packages = make([]PackageModel, 0, len(packages))
	for _, pkg := range packages {
		data.Packages = append(data.Packages, PackageModel{
			ID:              types.StringValue(pkg.ID),
			Type:            types.StringValue(pkg.Type),
			Name:            types.StringValue(pkg.Attributes.Name),
			URL:             types.StringValue(pkg.Attributes.URL),
			Hash:            types.StringValue(pkg.Attributes.Hash),
			BundleIDs:       common.StringsToTypesStrings(pkg.Attributes.BundleIDs),
			Description:     types.StringPointerValue(common.StringPointerOrNil(pkg.Attributes.Description)),
			Version:         types.StringPointerValue(common.StringPointerOrNil(pkg.Attributes.Version)),
			CreatedDateTime: types.StringPointerValue(common.StringPointerOrNil(pkg.Attributes.CreatedDateTime)),
			UpdatedDateTime: types.StringPointerValue(common.StringPointerOrNil(pkg.Attributes.UpdatedDateTime)),
		})
	}

	data.ID = types.StringValue(common.DataSourceID("axm_packages", nil))

	tflog.Debug(ctx, "Read packages", map[string]any{
		"package_count": len(data.Packages),
	})

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
