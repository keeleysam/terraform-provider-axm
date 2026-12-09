// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package mdm_command_execution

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

var _ datasource.DataSource = &MdmCommandExecutionDataSource{}

// NewMdmCommandExecutionDataSource returns a new data source for a device management command execution.
func NewMdmCommandExecutionDataSource() datasource.DataSource {
	return &MdmCommandExecutionDataSource{}
}

// MdmCommandExecutionDataSource defines the data source implementation.
type MdmCommandExecutionDataSource struct {
	client *client.Client
}

// MdmCommandExecutionDataSourceModel describes the data source data model.
type MdmCommandExecutionDataSourceModel struct {
	ID              types.String           `tfsdk:"id"`
	Timeouts        timeouts.Value         `tfsdk:"timeouts"`
	CommandType     types.String           `tfsdk:"command_type"`
	Channel         types.String           `tfsdk:"channel"`
	CreatedDateTime types.String           `tfsdk:"created_date_time"`
	DevicesAccepted types.Int64            `tfsdk:"devices_accepted"`
	DevicesRejected types.Int64            `tfsdk:"devices_rejected"`
	Error           types.String           `tfsdk:"error"`
	StatusSummary   *StatusSummaryModel    `tfsdk:"status_summary"`
	PerDeviceStatus []PerDeviceStatusModel `tfsdk:"per_device_status"`
}

// StatusSummaryModel counts the target devices by what they reported.
type StatusSummaryModel struct {
	Total        types.Int64 `tfsdk:"total"`
	Pending      types.Int64 `tfsdk:"pending"`
	Acknowledged types.Int64 `tfsdk:"acknowledged"`
	Error        types.Int64 `tfsdk:"error"`
}

// PerDeviceStatusModel is how one target device responded.
type PerDeviceStatusModel struct {
	SerialNumber        types.String      `tfsdk:"serial_number"`
	Status              types.String      `tfsdk:"status"`
	RespondedAtDateTime types.String      `tfsdk:"responded_at_date_time"`
	ErrorChain          []ErrorChainModel `tfsdk:"error_chain"`
}

// ErrorChainModel is one error a device reported.
type ErrorChainModel struct {
	LocalizedDescription types.String `tfsdk:"localized_description"`
	ErrorCode            types.Int64  `tfsdk:"error_code"`
	ErrorDomain          types.String `tfsdk:"error_domain"`
}

func (d *MdmCommandExecutionDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_mdm_command_execution"
}

func (d *MdmCommandExecutionDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Reads the status of a device management command that was sent to devices, as returned by Apple's `GET /v1/mdmCommandExecutions/{id}`: an aggregate summary and how each device responded. Reading an ID Apple does not know is an error. Commands reach only devices enrolled in Apple Business's built-in device management, the devices `axm_mdm_devices` returns, not devices managed by a third-party MDM server. Requires `scope = \"business.api\"` (Apple Business only).",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "The command execution's ID, assigned by Apple when the command is sent (for example by the `axm_mdm_command_execution` action).",
				Required:    true,
			},
			"timeouts": common.DataSourceTimeouts(ctx),
			"command_type": schema.StringAttribute{
				Description: "The command that was sent: `DEVICE_LOCK`, `ERASE_DEVICE`, `CLEAR_PASSCODE`, `SET_RECOVERY_LOCK`, `ROTATE_FILE_VAULT_KEY`, `SET_FIRMWARE_PASSWORD`, `ENABLE_LOST_MODE`, `DISABLE_LOST_MODE` or `PLAY_LOST_MODE_SOUND`.",
				Computed:    true,
			},
			"channel": schema.StringAttribute{
				Description: "The channel the command was sent on, such as `DEVICE`.",
				Computed:    true,
			},
			"created_date_time": schema.StringAttribute{
				Description: "The date and time the command was created.",
				Computed:    true,
			},
			"devices_accepted": schema.Int64Attribute{
				Description: "The number of devices that accepted the command. Apple reports it when the command is created, so it is usually null here.",
				Computed:    true,
			},
			"devices_rejected": schema.Int64Attribute{
				Description: "The number of devices that rejected the command. Apple reports it when the command is created, so it is usually null here.",
				Computed:    true,
			},
			"error": schema.StringAttribute{
				Description: "An error that applies to the whole command execution, if Apple reports one. Per-device errors are in `per_device_status`.",
				Computed:    true,
			},
			"status_summary": schema.SingleNestedAttribute{
				Description: "How many of the target devices are in each state.",
				Computed:    true,
				Attributes: map[string]schema.Attribute{
					"total": schema.Int64Attribute{
						Description: "The total number of devices targeted by the command.",
						Computed:    true,
					},
					"pending": schema.Int64Attribute{
						Description: "The number of devices that have not yet responded.",
						Computed:    true,
					},
					"acknowledged": schema.Int64Attribute{
						Description: "The number of devices that successfully acknowledged the command.",
						Computed:    true,
					},
					"error": schema.Int64Attribute{
						Description: "The number of devices that reported an error.",
						Computed:    true,
					},
				},
			},
			"per_device_status": schema.ListNestedAttribute{
				Description: "How each target device responded to the command.",
				Computed:    true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"serial_number": schema.StringAttribute{
							Description: "The serial number of the device.",
							Computed:    true,
						},
						"status": schema.StringAttribute{
							Description: "The current status of the command on this device. Apple does not list the values; its examples show `Acknowledged` and `Error`, capitalized as shown.",
							Computed:    true,
						},
						"responded_at_date_time": schema.StringAttribute{
							Description: "The date and time the device responded to the command. Null until it has.",
							Computed:    true,
						},
						"error_chain": schema.ListNestedAttribute{
							Description: "The errors the device reported, if the command failed. Empty otherwise.",
							Computed:    true,
							NestedObject: schema.NestedAttributeObject{
								Attributes: map[string]schema.Attribute{
									"localized_description": schema.StringAttribute{
										Description: "A human-readable description of the error.",
										Computed:    true,
									},
									"error_code": schema.Int64Attribute{
										Description: "The error code returned by the device.",
										Computed:    true,
									},
									"error_domain": schema.StringAttribute{
										Description: "The error domain that identifies the subsystem that generated the error.",
										Computed:    true,
									},
								},
							},
						},
					},
				},
			},
		},
	}
}

func (d *MdmCommandExecutionDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	c, diags := common.ConfigureClient(req.ProviderData, "Data Source")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if c != nil && !common.RequireBusinessScope(c, &resp.Diagnostics, "axm_mdm_command_execution data source") {
		return
	}
	d.client = c
}

func (d *MdmCommandExecutionDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data MdmCommandExecutionDataSourceModel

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
	execution, err := d.client.GetMdmCommandExecution(readCtx, id)
	if client.IsNotFound(err) {
		resp.Diagnostics.AddError("Command Execution Not Found", fmt.Sprintf("Apple reports no command execution with ID %q: %s", id, err))
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Unable to Read Command Execution", fmt.Sprintf("Command execution %q: %s", id, err))
		return
	}

	a := execution.Attributes
	data.CommandType = types.StringValue(string(a.CommandType))
	data.Channel = types.StringValue(a.Channel)
	data.CreatedDateTime = types.StringPointerValue(common.StringPointerOrNil(a.CreatedDateTime))
	data.DevicesAccepted = types.Int64PointerValue(a.DevicesAccepted)
	data.DevicesRejected = types.Int64PointerValue(a.DevicesRejected)
	data.Error = types.StringPointerValue(common.StringPointerOrNil(a.Error))
	data.StatusSummary = nil
	if a.StatusSummary != nil {
		data.StatusSummary = &StatusSummaryModel{
			Total:        types.Int64Value(a.StatusSummary.Total),
			Pending:      types.Int64Value(a.StatusSummary.Pending),
			Acknowledged: types.Int64Value(a.StatusSummary.Acknowledged),
			Error:        types.Int64Value(a.StatusSummary.Error),
		}
	}
	data.PerDeviceStatus = make([]PerDeviceStatusModel, 0, len(a.PerDeviceStatus))
	for _, device := range a.PerDeviceStatus {
		chain := make([]ErrorChainModel, 0, len(device.ErrorChain))
		for _, item := range device.ErrorChain {
			chain = append(chain, ErrorChainModel{
				LocalizedDescription: types.StringValue(item.LocalizedDescription),
				ErrorCode:            types.Int64Value(item.ErrorCode),
				ErrorDomain:          types.StringValue(item.ErrorDomain),
			})
		}
		data.PerDeviceStatus = append(data.PerDeviceStatus, PerDeviceStatusModel{
			SerialNumber:        types.StringValue(device.SerialNumber),
			Status:              types.StringValue(device.Status),
			RespondedAtDateTime: types.StringPointerValue(common.StringPointerOrNil(device.RespondedAtDateTime)),
			ErrorChain:          chain,
		})
	}

	tflog.Debug(ctx, "Read MDM command execution", map[string]any{
		"id":           id,
		"command_type": a.CommandType,
		"device_count": len(data.PerDeviceStatus),
	})

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
