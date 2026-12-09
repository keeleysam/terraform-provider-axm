// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package org_device_applecare_coverage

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

var _ datasource.DataSource = &OrgDeviceAppleCareCoverageDataSource{}

// NewOrgDeviceAppleCareCoverageDataSource returns a new data source for device AppleCare coverage.
func NewOrgDeviceAppleCareCoverageDataSource() datasource.DataSource {
	return &OrgDeviceAppleCareCoverageDataSource{}
}

// OrgDeviceAppleCareCoverageDataSource defines the data source implementation.
type OrgDeviceAppleCareCoverageDataSource struct {
	client *client.Client
}

// OrgDeviceAppleCareCoverageDataSourceModel describes the data source data model.
type OrgDeviceAppleCareCoverageDataSourceModel struct {
	ID                         types.String                      `tfsdk:"id"`
	Timeouts                   timeouts.Value                    `tfsdk:"timeouts"`
	AppleCareCoverageResources []OrgDeviceAppleCareCoverageModel `tfsdk:"applecare_coverage_resources"`
}

// OrgDeviceAppleCareCoverageModel describes an AppleCare coverage resource.
type OrgDeviceAppleCareCoverageModel struct {
	ID                     types.String `tfsdk:"id"`
	AgreementNumber        types.String `tfsdk:"agreement_number"`
	ContractCancelDateTime types.String `tfsdk:"contract_cancel_date_time"`
	Description            types.String `tfsdk:"description"`
	EndDateTime            types.String `tfsdk:"end_date_time"`
	IsCanceled             types.Bool   `tfsdk:"is_canceled"`
	IsRenewable            types.Bool   `tfsdk:"is_renewable"`
	PaymentType            types.String `tfsdk:"payment_type"`
	StartDateTime          types.String `tfsdk:"start_date_time"`
	Status                 types.String `tfsdk:"status"`
}

func (d *OrgDeviceAppleCareCoverageDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_org_device_applecare_coverage"
}

func (d *OrgDeviceAppleCareCoverageDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Retrieves the AppleCare coverage of one organization device. A device can have several coverages, for example its Limited Warranty and an AppleCare plan, so the result is a list. Whether Apple answers an unknown serial number with an error or an empty list has not been checked. Works with either provider scope, `business.api` or `school.api`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The device's serial number, which is Apple's ID for an organization device.",
				Required:    true,
			},
			"timeouts": common.DataSourceTimeouts(ctx),
			"applecare_coverage_resources": schema.ListNestedAttribute{
				Description: "The device's coverages, in the order Apple returns them.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							Description: "The coverage's ID, assigned by Apple.",
							Computed:    true,
						},
						"agreement_number": schema.StringAttribute{
							Description: "Agreement number associated with device coverage. This field isn't applicable for Limited Warranty and AppleCare+ for Business.",
							Computed:    true,
						},
						"contract_cancel_date_time": schema.StringAttribute{
							Description: "UTC date when coverage was canceled for the device. This field isn't applicable for Limited Warranty and AppleCare+ for Business.",
							Computed:    true,
						},
						"description": schema.StringAttribute{
							Description: "Description of device coverage.",
							Computed:    true,
						},
						"end_date_time": schema.StringAttribute{
							Description: "UTC date when coverage period ends for the device. This field isn't applicable for AppleCare+ for Business.",
							Computed:    true,
						},
						"is_canceled": schema.BoolAttribute{
							Description: "Indicates whether coverage is canceled for the device. This field isn't applicable for Limited Warranty and AppleCare+ for Business.",
							Computed:    true,
						},
						"is_renewable": schema.BoolAttribute{
							Description: "Indicates whether coverage renews after `end_date_time` for the device. This field isn't applicable for Limited Warranty.",
							Computed:    true,
						},
						"payment_type": schema.StringAttribute{
							Description: "Payment type of device coverage: `ABE_SUBSCRIPTION`, `PAID_UP_FRONT`, `SUBSCRIPTION` or `NONE`.",
							Computed:    true,
						},
						"start_date_time": schema.StringAttribute{
							Description: "UTC date when coverage period commenced. For AppleCare+ for Business, it's UTC date when a device enrolls into the plan.",
							Computed:    true,
						},
						"status": schema.StringAttribute{
							Description: "The current status of device coverage: `ACTIVE` or `INACTIVE`.",
							Computed:    true,
						},
					},
				},
			},
		},
	}
}

func (d *OrgDeviceAppleCareCoverageDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	c, diags := common.ConfigureClient(req.ProviderData, "Data Source")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	d.client = c
}

func (d *OrgDeviceAppleCareCoverageDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data OrgDeviceAppleCareCoverageDataSourceModel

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

	applecarecoverage, err := d.client.GetOrgDeviceAppleCareCoverage(readCtx, data.ID.ValueString(), nil)
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to Read Org Device AppleCare Coverage",
			err.Error(),
		)
		return
	}

	data.AppleCareCoverageResources = make([]OrgDeviceAppleCareCoverageModel, 0, len(applecarecoverage))
	for _, coverage := range applecarecoverage {
		coverageModel := OrgDeviceAppleCareCoverageModel{
			ID:                     types.StringValue(coverage.ID),
			AgreementNumber:        types.StringValue(coverage.Attributes.AgreementNumber),
			ContractCancelDateTime: types.StringValue(coverage.Attributes.ContractCancelDateTime),
			Description:            types.StringValue(coverage.Attributes.Description),
			EndDateTime:            types.StringValue(coverage.Attributes.EndDateTime),
			IsCanceled:             types.BoolValue(coverage.Attributes.IsCanceled),
			IsRenewable:            types.BoolValue(coverage.Attributes.IsRenewable),
			PaymentType:            types.StringValue(coverage.Attributes.PaymentType),
			StartDateTime:          types.StringValue(coverage.Attributes.StartDateTime),
			Status:                 types.StringValue(coverage.Attributes.Status),
		}

		data.AppleCareCoverageResources = append(data.AppleCareCoverageResources, coverageModel)
	}

	tflog.Debug(ctx, "Read org device applecare coverage", map[string]any{
		"resource_count": len(data.AppleCareCoverageResources),
	})

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
