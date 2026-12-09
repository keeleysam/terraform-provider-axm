// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package org_device_activity

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/neilmartin83/terraform-provider-axm/internal/client"
	"github.com/neilmartin83/terraform-provider-axm/internal/common"
)

var _ datasource.DataSource = &OrgDeviceActivityDataSource{}

// NewOrgDeviceActivityDataSource returns a new data source for an organization device activity.
func NewOrgDeviceActivityDataSource() datasource.DataSource {
	return &OrgDeviceActivityDataSource{}
}

// OrgDeviceActivityDataSource defines the data source implementation.
type OrgDeviceActivityDataSource struct {
	client *client.Client
}

// OrgDeviceActivityDataSourceModel describes the data source data model.
type OrgDeviceActivityDataSourceModel struct {
	ID                types.String   `tfsdk:"id"`
	Timeouts          timeouts.Value `tfsdk:"timeouts"`
	Status            types.String   `tfsdk:"status"`
	SubStatus         types.String   `tfsdk:"sub_status"`
	CreatedDateTime   types.String   `tfsdk:"created_date_time"`
	CompletedDateTime types.String   `tfsdk:"completed_date_time"`
	DownloadURL       types.String   `tfsdk:"download_url"`
}

func (d *OrgDeviceActivityDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_org_device_activity"
}

func (d *OrgDeviceActivityDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Reads an organization device activity, the record Apple keeps of an assignment, unassignment, migration or release request, as returned by `GET /v1/orgDeviceActivities/{id}`. Apple only keeps activities for 30 days. Reading an ID Apple does not know is an error.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The activity's ID, assigned by Apple when the activity is created.",
				Required:    true,
			},
			"timeouts": common.DataSourceTimeouts(ctx),
			"status": schema.StringAttribute{
				Description: "The top-level status of the activity: `COMPLETED`, `IN_PROGRESS`, `STOPPED` or `FAILED`.",
				Computed:    true,
			},
			"sub_status": schema.StringAttribute{
				Description: "The low-level status of the activity: `SUBMITTED`, `PRE_PROCESSING`, `PENDING`, `PROCESSING`, `POST_PROCESSING`, `STOPPING`, `COMPLETED_WITH_SUCCESS`, `COMPLETED_WITH_ERROR`, `COMPLETED_WITH_FAILURE` (some devices failed; see the log at `download_url`) or `COMPLETED_POST_PROCESSING_FAILED`.",
				Computed:    true,
			},
			"created_date_time": schema.StringAttribute{
				Description: "The date and time the activity was created.",
				Computed:    true,
			},
			"completed_date_time": schema.StringAttribute{
				Description: "The date and time the activity completed. Null until it has.",
				Computed:    true,
			},
			"download_url": schema.StringAttribute{
				Description: "A short-lived presigned URL for downloading the activity log as a CSV file, null until the activity completes. It is stored in Terraform state like any other attribute and grants access to the log until it expires (soon after Apple issues it), so it is marked sensitive: protect the state, and read the data source again for a fresh URL rather than reusing one from state.",
				Computed:    true,
				Sensitive:   true,
			},
		},
	}
}

func (d *OrgDeviceActivityDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	c, diags := common.ConfigureClient(req.ProviderData, "Data Source")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	d.client = c
}

func (d *OrgDeviceActivityDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data OrgDeviceActivityDataSourceModel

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

	id := data.ID.ValueString()
	activity, err := d.client.GetOrgDeviceActivity(readCtx, id, nil)
	if client.IsNotFound(err) {
		resp.Diagnostics.AddError("Activity Not Found", fmt.Sprintf("Apple reports no organization device activity with ID %q, which may be older than the 30 days Apple keeps: %s", id, err))
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to Read Activity", fmt.Sprintf("Activity %q: %s", id, err))
		return
	}

	a := activity.Attributes
	data.Status = types.StringValue(a.Status)
	data.SubStatus = types.StringValue(a.SubStatus)
	data.CreatedDateTime = types.StringPointerValue(common.StringPointerOrNil(a.CreatedDateTime))
	data.CompletedDateTime = types.StringPointerValue(common.StringPointerOrNil(a.CompletedDateTime))
	data.DownloadURL = types.StringPointerValue(common.StringPointerOrNil(a.DownloadURL))

	tflog.Debug(ctx, "Read org device activity", map[string]any{
		"id":         id,
		"status":     a.Status,
		"sub_status": a.SubStatus,
	})

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
