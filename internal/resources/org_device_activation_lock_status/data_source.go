// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package org_device_activation_lock_status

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

var _ datasource.DataSource = &OrgDeviceActivationLockStatusDataSource{}

// NewOrgDeviceActivationLockStatusDataSource returns a new data source for a device's Activation Lock status.
func NewOrgDeviceActivationLockStatusDataSource() datasource.DataSource {
	return &OrgDeviceActivationLockStatusDataSource{}
}

// OrgDeviceActivationLockStatusDataSource defines the data source implementation.
type OrgDeviceActivationLockStatusDataSource struct {
	client *client.Client
}

// OrgDeviceActivationLockStatusDataSourceModel describes the data source data model.
type OrgDeviceActivationLockStatusDataSourceModel struct {
	ID       types.String   `tfsdk:"id"`
	Timeouts timeouts.Value `tfsdk:"timeouts"`
	IsLocked types.Bool     `tfsdk:"is_locked"`
	LockType types.String   `tfsdk:"lock_type"`
}

func (d *OrgDeviceActivationLockStatusDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_org_device_activation_lock_status"
}

func (d *OrgDeviceActivationLockStatusDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Retrieves the Activation Lock status of one organization device. Reading a device that does not exist in the organization is an error. Apple notes that the request can also fail with a server error when the device reports an internal lock state that is not valid for a managed device.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The device's serial number, which is Apple's ID for an organization device.",
				Required:    true,
			},
			"timeouts": common.DataSourceTimeouts(ctx),
			"is_locked": schema.BoolAttribute{
				Description: "Whether Activation Lock is enabled on the device.",
				Computed:    true,
			},
			"lock_type": schema.StringAttribute{
				Description: "The type of Activation Lock when `is_locked` is true: `MDM` (set by the device management service), `USER` (set by the user with their personal Apple Account) or `NONE`.",
				Computed:    true,
			},
		},
	}
}

func (d *OrgDeviceActivationLockStatusDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	c, diags := common.ConfigureClient(req.ProviderData, "Data Source")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	d.client = c
}

func (d *OrgDeviceActivationLockStatusDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data OrgDeviceActivationLockStatusDataSourceModel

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

	serial := data.ID.ValueString()
	status, err := d.client.GetOrgDeviceActivationLockStatus(readCtx, serial)
	if client.IsNotFound(err) {
		resp.Diagnostics.AddError(
			"Device Not Found",
			fmt.Sprintf("Apple reports no device with serial number %q in this organization: %s", serial, err),
		)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError(
			"Unable to Read Activation Lock Status",
			fmt.Sprintf("Device %q: %s", serial, err),
		)
		return
	}

	data.IsLocked = types.BoolValue(status.Attributes.IsLocked)
	data.LockType = types.StringValue(status.Attributes.LockType)

	tflog.Debug(ctx, "Read org device activation lock status", map[string]any{
		"id":        serial,
		"is_locked": status.Attributes.IsLocked,
		"lock_type": status.Attributes.LockType,
	})

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
