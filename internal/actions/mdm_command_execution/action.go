// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

// Package mdm_command_execution implements the axm_mdm_command_execution action, which sends a device management command to devices on Apple's built-in device management and waits for them to answer.
package mdm_command_execution

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/action/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/action"
	"github.com/hashicorp/terraform-plugin-framework/action/schema"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/neilmartin83/terraform-provider-axm/internal/client"
	"github.com/neilmartin83/terraform-provider-axm/internal/common"
)

// defaultInvokeTimeout bounds sending the command and waiting for every device to answer. A device that is online answers within seconds of Apple's push notification; an offline one answers when it next checks in.
const defaultInvokeTimeout = 10 * time.Minute

// pollInterval is how often the execution's status is checked while devices have not answered.
var pollInterval = 10 * time.Second

// channel is the value of Apple's required `channel` attribute. "DEVICE" is the only value Apple documents.
const channel = "DEVICE"

var (
	_ action.ActionWithConfigure      = &MdmCommandExecutionAction{}
	_ action.ActionWithValidateConfig = &MdmCommandExecutionAction{}
)

// MdmCommandExecutionAction sends POST /v1/mdmCommandExecutions and polls GET /v1/mdmCommandExecutions/{id} until every device has answered.
type MdmCommandExecutionAction struct {
	client *client.Client
}

// MdmCommandExecutionActionModel is the action's configuration. The parameters are Apple's MdmCommandParams members.
type MdmCommandExecutionActionModel struct {
	CommandType            types.String   `tfsdk:"command_type"`
	SerialNumbers          types.Set      `tfsdk:"serial_numbers"`
	Message                types.String   `tfsdk:"message"`
	PhoneNumber            types.String   `tfsdk:"phone_number"`
	Footnote               types.String   `tfsdk:"footnote"`
	NewPassword            types.String   `tfsdk:"new_password"`
	CurrentPassword        types.String   `tfsdk:"current_password"`
	Password               types.String   `tfsdk:"password"`
	PreserveDataPlan       types.Bool     `tfsdk:"preserve_data_plan"`
	DisallowProximitySetup types.Bool     `tfsdk:"disallow_proximity_setup"`
	KeyType                types.String   `tfsdk:"key_type"`
	Timeouts               timeouts.Value `tfsdk:"timeouts"`
}

// commandParam is one MdmCommandParams member: its attribute name, Apple's JSON name, the command types Apple's documentation says it applies to, and how to read it from the model.
type commandParam struct {
	attribute string
	api       string
	commands  []client.MdmCommandType
	value     func(m *MdmCommandExecutionActionModel) attr.Value
}

// commandParams lists every MdmCommandParams member, from Apple's MdmCommandParams page.
var commandParams = []commandParam{
	{"message", "message", []client.MdmCommandType{client.MdmCommandDeviceLock, client.MdmCommandEnableLostMode}, func(m *MdmCommandExecutionActionModel) attr.Value { return m.Message }},
	{"phone_number", "phoneNumber", []client.MdmCommandType{client.MdmCommandDeviceLock, client.MdmCommandEnableLostMode}, func(m *MdmCommandExecutionActionModel) attr.Value { return m.PhoneNumber }},
	{"footnote", "footnote", []client.MdmCommandType{client.MdmCommandEnableLostMode}, func(m *MdmCommandExecutionActionModel) attr.Value { return m.Footnote }},
	{"new_password", "newPassword", []client.MdmCommandType{client.MdmCommandSetRecoveryLock, client.MdmCommandSetFirmwarePassword}, func(m *MdmCommandExecutionActionModel) attr.Value { return m.NewPassword }},
	{"current_password", "currentPassword", []client.MdmCommandType{client.MdmCommandSetRecoveryLock, client.MdmCommandSetFirmwarePassword}, func(m *MdmCommandExecutionActionModel) attr.Value { return m.CurrentPassword }},
	{"password", "password", []client.MdmCommandType{client.MdmCommandSetFirmwarePassword}, func(m *MdmCommandExecutionActionModel) attr.Value { return m.Password }},
	{"preserve_data_plan", "preserveDataPlan", []client.MdmCommandType{client.MdmCommandEraseDevice}, func(m *MdmCommandExecutionActionModel) attr.Value { return m.PreserveDataPlan }},
	{"disallow_proximity_setup", "disallowProximitySetup", []client.MdmCommandType{client.MdmCommandEraseDevice}, func(m *MdmCommandExecutionActionModel) attr.Value { return m.DisallowProximitySetup }},
	{"key_type", "keyType", []client.MdmCommandType{client.MdmCommandRotateFileVaultKey}, func(m *MdmCommandExecutionActionModel) attr.Value { return m.KeyType }},
}

// commandTypes are Apple's MdmCommandType values, in Apple's order.
var commandTypes = []client.MdmCommandType{
	client.MdmCommandDeviceLock,
	client.MdmCommandEraseDevice,
	client.MdmCommandClearPasscode,
	client.MdmCommandSetRecoveryLock,
	client.MdmCommandRotateFileVaultKey,
	client.MdmCommandSetFirmwarePassword,
	client.MdmCommandEnableLostMode,
	client.MdmCommandDisableLostMode,
	client.MdmCommandPlayLostModeSound,
}

// NewMdmCommandExecutionAction returns the axm_mdm_command_execution action.
func NewMdmCommandExecutionAction() action.Action {
	return &MdmCommandExecutionAction{}
}

func (a *MdmCommandExecutionAction) Metadata(ctx context.Context, req action.MetadataRequest, resp *action.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_mdm_command_execution"
}

// appliesTo describes the command types a parameter applies to, for its attribute description.
func appliesTo(attribute string) string {
	for _, p := range commandParams {
		if p.attribute == attribute {
			names := make([]string, len(p.commands))
			for i, c := range p.commands {
				names[i] = "`" + string(c) + "`"
			}
			return "Applies to " + joinAnd(names) + "."
		}
	}
	panic("unknown command parameter " + attribute)
}

func (a *MdmCommandExecutionAction) Schema(ctx context.Context, req action.SchemaRequest, resp *action.SchemaResponse) {
	commandTypeValues := make([]string, len(commandTypes))
	for i, c := range commandTypes {
		commandTypeValues[i] = string(c)
	}
	passwordNote := " Write-only: it is sent only to Apple, never stored in state and redacted from the provider's logs. Pass it as an ephemeral value (an ephemeral variable or ephemeral resource) to keep it out of saved plan files too."

	resp.Schema = schema.Schema{
		MarkdownDescription: "Sends a device management command (Apple Business API 2.9, `POST /v1/mdmCommandExecutions`) to up to 100 devices and waits until every device has answered. Commands reach only devices enrolled in Apple Business's built-in device management; Apple rejects any other serial number, including devices managed by a third-party MDM server. Apple accepts or rejects each device separately: devices it accepts are sent the command even when others are rejected, and the action then fails and names the rejected ones. The action also fails when a device reports an error (the message names the serial number and the device's error chain), or when a device has not answered by the timeout. The command always goes to the device channel (`DEVICE`), the only channel Apple documents. Run it with `terraform apply -invoke=action.axm_mdm_command_execution.<name>` or from an `action_trigger`. Requires `scope = \"business.api\"`.\n\n`ERASE_DEVICE`, `CLEAR_PASSCODE`, `SET_RECOVERY_LOCK` and `SET_FIRMWARE_PASSWORD` cannot be undone or can lock people out of devices, and there is no confirmation step: the action sends whatever serial numbers its configuration produces. Read the warnings on this page before using them.",
		Attributes: map[string]schema.Attribute{
			"command_type": schema.StringAttribute{
				Required:            true,
				MarkdownDescription: "The command to send, one of Apple's MdmCommandType values: `DEVICE_LOCK` locks a Mac or Apple Vision Pro, with an optional message and phone number; a locked Mac needs a PIN to unlock, which this API neither takes nor returns. `ERASE_DEVICE` erases all content and settings (irreversible). `CLEAR_PASSCODE` removes the passcode from a supervised iPhone or iPad (leaves it unlocked). `SET_RECOVERY_LOCK` sets or changes the recovery lock password on a Mac with Apple silicon. `ROTATE_FILE_VAULT_KEY` rotates a Mac's FileVault recovery key. `SET_FIRMWARE_PASSWORD` sets or changes the firmware password on an Intel-based Mac. `ENABLE_LOST_MODE` puts a supervised iPhone or iPad in Lost Mode (requires `message`, `phone_number`, or both). `DISABLE_LOST_MODE` takes an iPhone or iPad out of Lost Mode. `PLAY_LOST_MODE_SOUND` plays a sound on an iPhone or iPad in Lost Mode. Apple refuses `DEVICE_LOCK`, `ERASE_DEVICE`, `CLEAR_PASSCODE` and the Lost Mode commands for devices with the `BYOD` enrollment type, refuses `DEVICE_LOCK` while a lock is pending or when the device is already locked, and a device in Lost Mode rejects every other command (error 12078) until Lost Mode is disabled.",
				Validators:          []validator.String{stringvalidator.OneOf(commandTypeValues...)},
			},
			"serial_numbers": schema.SetAttribute{
				Required:            true,
				ElementType:         types.StringType,
				MarkdownDescription: "The serial numbers of the devices to send the command to, between 1 and 100 (Apple's limit). They can come from any expression, including data sources such as `axm_mdm_devices` or `axm_org_devices`; scope destructive commands carefully, as this page describes.",
				Validators: []validator.Set{
					setvalidator.SizeBetween(1, client.MaxMdmCommandTargets),
					setvalidator.ValueStringsAre(stringvalidator.LengthAtLeast(1)),
				},
			},
			"message": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "A message to show on the device's Lock Screen. " + appliesTo("message") + " `ENABLE_LOST_MODE` requires `message`, `phone_number`, or both. Must not be empty.",
				Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"phone_number": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "A phone number to show on the device's Lock Screen. " + appliesTo("phone_number") + " Must not be empty.",
				Validators:          []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"footnote": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "A footnote to show on the device's Lock Screen. " + appliesTo("footnote"),
			},
			"new_password": schema.StringAttribute{
				Optional:            true,
				WriteOnly:           true,
				MarkdownDescription: "The password to set. " + appliesTo("new_password") + " The provider requires it for both, although Apple marks no parameter as required. An empty string is sent to Apple as is; whether Apple then clears the password, as the MDM protocol does for a recovery lock, has not been checked." + passwordNote,
			},
			"current_password": schema.StringAttribute{
				Optional:            true,
				WriteOnly:           true,
				MarkdownDescription: "The current password, if one is already set. " + appliesTo("current_password") + passwordNote,
			},
			"password": schema.StringAttribute{
				Optional:            true,
				WriteOnly:           true,
				MarkdownDescription: "Apple's `password` parameter, which Apple describes only as \"a password value\". " + appliesTo("password") + passwordNote,
			},
			"preserve_data_plan": schema.BoolAttribute{
				Optional:            true,
				MarkdownDescription: "Whether to keep the cellular data plan when erasing the device. " + appliesTo("preserve_data_plan"),
			},
			"disallow_proximity_setup": schema.BoolAttribute{
				Optional:            true,
				MarkdownDescription: "Whether to prevent the erased device from using proximity setup. " + appliesTo("disallow_proximity_setup"),
			},
			"key_type": schema.StringAttribute{
				Optional:            true,
				MarkdownDescription: "The type of FileVault key to rotate, passed to Apple as is (Apple does not list the values). " + appliesTo("key_type"),
			},
			"timeouts": timeouts.AttributesWithOpts(ctx, timeouts.Opts{
				InvokeDescription: "How long to wait for Apple to accept the command and for every device to answer, as a duration such as \"30m\". Defaults to 10 minutes. A device that is offline answers when it next checks in; when the timeout passes first, the action fails but Apple keeps the command queued.",
			}),
		},
	}
}

func (a *MdmCommandExecutionAction) Configure(ctx context.Context, req action.ConfigureRequest, resp *action.ConfigureResponse) {
	c, diags := common.ConfigureClient(req.ProviderData, "Action")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if c != nil && !common.RequireBusinessScope(c, &resp.Diagnostics, "axm_mdm_command_execution action") {
		return
	}
	a.client = c
}

/*
ValidateConfig applies the parameter rules from Apple's MdmCommandParams and MdmCommandType pages: a parameter may only be set for the command types it applies to, and ENABLE_LOST_MODE needs message, phone_number or both.

SET_RECOVERY_LOCK and SET_FIRMWARE_PASSWORD also need new_password. Apple marks no parameter as required, but both commands exist to set a password and newPassword is the member Apple describes as "the new password to set". An unknown value counts as set, and an unrecognized command_type is left to the attribute's OneOf validator.
*/
func (a *MdmCommandExecutionAction) ValidateConfig(ctx context.Context, req action.ValidateConfigRequest, resp *action.ValidateConfigResponse) {
	var config MdmCommandExecutionActionModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() || config.CommandType.IsNull() || config.CommandType.IsUnknown() {
		return
	}
	commandType := client.MdmCommandType(config.CommandType.ValueString())
	if !slices.Contains(commandTypes, commandType) {
		return
	}

	for _, p := range commandParams {
		if p.value(&config).IsNull() || slices.Contains(p.commands, commandType) {
			continue
		}
		names := make([]string, len(p.commands))
		for i, c := range p.commands {
			names[i] = string(c)
		}
		resp.Diagnostics.AddAttributeError(path.Root(p.attribute), "Parameter Does Not Apply", fmt.Sprintf("%s applies only to %s, but command_type is %s. Remove it or change command_type.", p.attribute, joinAnd(names), commandType))
	}

	switch commandType {
	case client.MdmCommandEnableLostMode:
		if config.Message.IsNull() && config.PhoneNumber.IsNull() {
			resp.Diagnostics.AddAttributeError(path.Root("message"), "Missing Command Parameter", "ENABLE_LOST_MODE requires message, phone_number, or both, to show on the device's Lock Screen.")
		}
	case client.MdmCommandSetRecoveryLock, client.MdmCommandSetFirmwarePassword:
		if config.NewPassword.IsNull() {
			resp.Diagnostics.AddAttributeError(path.Root("new_password"), "Missing Command Parameter", fmt.Sprintf("%s requires new_password, the password to set.", commandType))
		}
	}
}

func (a *MdmCommandExecutionAction) Invoke(ctx context.Context, req action.InvokeRequest, resp *action.InvokeResponse) {
	var config MdmCommandExecutionActionModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	timeout, diags := config.Timeouts.Invoke(ctx, defaultInvokeTimeout)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var serials []string
	resp.Diagnostics.Append(config.SerialNumbers.ElementsAs(ctx, &serials, false)...)
	if resp.Diagnostics.HasError() {
		return
	}
	slices.Sort(serials)

	params := map[string]any{}
	for _, p := range commandParams {
		switch v := p.value(&config).(type) {
		case types.String:
			if !v.IsNull() {
				params[p.api] = v.ValueString()
			}
		case types.Bool:
			if !v.IsNull() {
				params[p.api] = v.ValueBool()
			}
		}
	}

	commandType := client.MdmCommandType(config.CommandType.ValueString())
	created, err := a.client.CreateMdmCommandExecution(ctx, client.MdmCommandExecutionRequest{
		CommandType:   commandType,
		Channel:       channel,
		SerialNumbers: serials,
		Params:        params,
	})
	if err != nil {
		var apiErr *client.APIError
		if errors.As(err, &apiErr) {
			resp.Diagnostics.AddError("Command Execution Failed", fmt.Sprintf("Apple refused the %s command for %d device(s), so nothing was sent to them: %s", commandType, len(serials), err))
		} else {
			resp.Diagnostics.AddError("Command Execution Failed", fmt.Sprintf("The request for the %s command for %d device(s) failed without an answer from Apple: %s. It may still have reached Apple, so the command may be queued for the devices. Before invoking again, check the devices in Apple Business and read any execution you find there with the axm_mdm_command_execution data source.", commandType, len(serials), err))
		}
		return
	}

	accepted, rejected := created.Attributes.DevicesAccepted, created.Attributes.DevicesRejected
	if accepted != nil && *accepted == 0 {
		resp.Diagnostics.AddError("Command Rejected", fmt.Sprintf("Apple rejected the %s command for all %d device(s) (execution %s): %s. %s", commandType, len(serials), created.ID, strings.Join(serials, ", "), rejectionHint))
		return
	}
	if accepted != nil {
		resp.SendProgress(action.InvokeProgressEvent{Message: fmt.Sprintf("Apple accepted the %s command for %d of %d device(s) (execution %s); waiting for the devices to answer.", commandType, *accepted, len(serials), created.ID)})
	} else {
		resp.SendProgress(action.InvokeProgressEvent{Message: fmt.Sprintf("Apple accepted the %s command (execution %s) without saying how many of the %d device(s) it accepted; waiting for the devices to answer.", commandType, created.ID, len(serials))})
	}

	execution, err := a.client.WaitForMdmCommandExecution(ctx, created.ID, pollInterval)
	var cmdErr *client.MdmCommandError
	switch {
	case err == nil:
	case errors.As(err, &cmdErr):
		resp.Diagnostics.AddError("Command Execution Failed", err.Error())
	default:
		summary, detail := waitFailure(ctx, err, timeout, commandType, created.ID, execution)
		resp.Diagnostics.AddError(summary, detail)
		return
	}

	missing := missingSerials(serials, execution)
	rejectedCount := int64(len(missing))
	if rejected != nil {
		rejectedCount = *rejected
	}
	if rejectedCount > 0 {
		list := ""
		if len(missing) > 0 {
			list = ": " + strings.Join(missing, ", ")
		}
		resp.Diagnostics.AddError("Command Rejected", fmt.Sprintf("Apple rejected the %s command for %d of %d device(s) (execution %s)%s. %s", commandType, rejectedCount, len(serials), created.ID, list, rejectionHint))
	}
	if resp.Diagnostics.HasError() {
		return
	}
	resp.SendProgress(action.InvokeProgressEvent{Message: fmt.Sprintf("%s acknowledged by all %d device(s) (execution %s).", commandType, len(execution.Attributes.PerDeviceStatus), created.ID)})
}

/*
waitFailure describes an error from WaitForMdmCommandExecution other than an *client.MdmCommandError, as a diagnostic summary and detail. ctx is the context the wait ran under, which classifies errors that do not wrap the context's own error.

A canceled run (Ctrl-C) and a timeout both name the execution and the devices still pending, because Apple keeps the command queued either way.
*/
func waitFailure(ctx context.Context, err error, timeout time.Duration, commandType client.MdmCommandType, id string, execution *client.MdmCommandExecution) (string, string) {
	cause := err
	if !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) && ctx.Err() != nil {
		cause = ctx.Err()
	}
	queued := fmt.Sprintf("Still pending: %s. Apple keeps the command queued and a device runs it when it next checks in; look up the outcome later with the axm_mdm_command_execution data source (id = %q).", pendingSerials(execution), id)
	switch {
	case errors.Is(cause, context.Canceled):
		return "Command Execution Canceled", fmt.Sprintf("The run was canceled while waiting for the devices to answer the %s command (execution %s). %s", commandType, id, queued)
	case errors.Is(cause, context.DeadlineExceeded):
		return "Command Execution Timed Out", fmt.Sprintf("Waited %s for the devices to answer the %s command (execution %s). %s", timeout, commandType, id, queued)
	default:
		return "Command Execution Failed", fmt.Sprintf("Apple accepted the %s command (execution %s), but its status could not be read: %s", commandType, id, err)
	}
}

// rejectionHint explains the rejections Apple documents.
const rejectionHint = "Commands reach only devices enrolled in Apple Business's built-in device management, and Apple refuses some command types for some devices (for example devices with the BYOD enrollment type, or a device with a lock or erase already pending)."

// pendingSerials lists the devices that had not answered when polling stopped.
func pendingSerials(execution *client.MdmCommandExecution) string {
	if execution == nil {
		return "every device (Apple reported no status yet)"
	}
	var pending []string
	for _, d := range execution.Attributes.PerDeviceStatus {
		if d.Status != client.MdmCommandStatusAcknowledged && d.Status != client.MdmCommandStatusError {
			pending = append(pending, d.SerialNumber)
		}
	}
	if len(pending) == 0 {
		return "no device listed by Apple"
	}
	return strings.Join(pending, ", ")
}

// missingSerials lists the requested serial numbers that Apple's per-device status does not mention, which are the rejected ones.
func missingSerials(serials []string, execution *client.MdmCommandExecution) []string {
	if execution == nil {
		return nil
	}
	var missing []string
	for _, serial := range serials {
		if !slices.ContainsFunc(execution.Attributes.PerDeviceStatus, func(d client.MdmPerDeviceStatus) bool { return d.SerialNumber == serial }) {
			missing = append(missing, serial)
		}
	}
	return missing
}

// joinAnd joins names as "a", "a and b" or "a, b and c".
func joinAnd(names []string) string {
	if len(names) <= 1 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}
