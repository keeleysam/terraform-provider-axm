// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package org_device_assigned_server

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/neilmartin83/terraform-provider-axm/internal/client"
	"github.com/neilmartin83/terraform-provider-axm/internal/common"
)

// activityPollInterval is how often a submitted activity is polled. Apple finishes assignment activities within seconds.
var activityPollInterval = 5 * time.Second

// confirmAttempts is how many times the assignment is read after a successful activity before a mismatch is reported, in case Apple is slow to reflect it.
const confirmAttempts = 5

/*
managedServerKey is the private state key holding the MDM server Terraform assigned the device to (or found it on at import).

Read records Apple's current server in mdm_server_id so a move outside Terraform shows as drift, which means the refreshed state cannot tell destroy whether Terraform put the device there. Delete compares Apple's server with this value instead.
*/
const managedServerKey = "managed_server"

type managedServer struct {
	MdmServerID string `json:"mdm_server_id"`
}

// privateState is the part of the framework's private state handling the resource uses.
type privateState interface {
	GetKey(ctx context.Context, key string) ([]byte, diag.Diagnostics)
	SetKey(ctx context.Context, key string, value []byte) diag.Diagnostics
}

func getManagedServer(ctx context.Context, p privateState) (string, diag.Diagnostics) {
	raw, diags := p.GetKey(ctx, managedServerKey)
	if diags.HasError() || len(raw) == 0 {
		return "", diags
	}
	var m managedServer
	if err := json.Unmarshal(raw, &m); err != nil {
		diags.AddError("Invalid private state", fmt.Sprintf("Could not decode %s: %v", managedServerKey, err))
		return "", diags
	}
	return m.MdmServerID, diags
}

func setManagedServer(ctx context.Context, p privateState, serverID string) diag.Diagnostics {
	raw, err := json.Marshal(managedServer{MdmServerID: serverID})
	if err != nil {
		var diags diag.Diagnostics
		diags.AddError("Invalid private state", err.Error())
		return diags
	}
	return p.SetKey(ctx, managedServerKey, raw)
}

func withTimeout(ctx context.Context, get func(context.Context, time.Duration) (time.Duration, diag.Diagnostics), def time.Duration, diags *diag.Diagnostics) (context.Context, context.CancelFunc) {
	d, timeoutDiags := get(ctx, def)
	diags.Append(timeoutDiags...)
	return context.WithTimeout(ctx, d)
}

// Create submits whatever activity puts the device on mdm_server_id (none if it is already there) and records what Apple then reports. If the device ends up on no server, nothing is saved.
func (r *OrgDeviceAssignedServerResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan assignedServerModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := withTimeout(ctx, plan.Timeouts.Create, defaultCreateTimeout, &resp.Diagnostics)
	defer cancel()
	if resp.Diagnostics.HasError() {
		return
	}

	facts, ok := r.apply(ctx, plan, &resp.Diagnostics)
	if !ok || facts.serverID == "" {
		return
	}
	state := plan
	state.applyFacts(facts)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(setIdentity(ctx, resp.Identity, state.SerialNumber)...)
	resp.Diagnostics.Append(setManagedServer(ctx, resp.Private, plan.MdmServerID.ValueString())...)
}

/*
Read records the server Apple reports and the device's migration status. A device that is unassigned, or no longer in the organization, is removed from state. The identity is set even then, because the framework requires one after an import by ID, and Terraform then reports the import of a missing object.

Undecodable private state is an error and is left as it is. When private state has no managed server (state written without it, for example by hand), Terraform's last known assignment, the prior mdm_server_id, is recorded as managed; Apple's current server is recorded only on the first read after an import, when there is no prior mdm_server_id (ImportState normally records it already).
*/
func (r *OrgDeviceAssignedServerResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state assignedServerModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	managed, diags := getManagedServer(ctx, req.Private)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	priorServer := state.MdmServerID.ValueString()
	readCtx, cancel, diags := common.ResolveReadTimeout(ctx, state.Timeouts, common.DefaultReadTimeout)
	resp.Diagnostics.Append(diags...)
	defer cancel()
	if resp.Diagnostics.HasError() {
		return
	}

	serial := state.SerialNumber.ValueString()
	facts, found, err := r.readDevice(readCtx, serial)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read device assignment", fmt.Sprintf("Reading device %q failed: %v", serial, err))
		return
	}
	if !found || facts.serverID == "" {
		tflog.Info(ctx, "Device is not assigned to an MDM server; removing it from state", map[string]any{"serial_number": serial})
		resp.Diagnostics.Append(setIdentity(ctx, resp.Identity, state.SerialNumber)...)
		resp.State.RemoveResource(ctx)
		return
	}

	state.applyFacts(facts)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(setIdentity(ctx, resp.Identity, state.SerialNumber)...)

	if managed == "" {
		adopt := priorServer
		if adopt == "" {
			adopt = facts.serverID
		}
		resp.Diagnostics.Append(setManagedServer(ctx, resp.Private, adopt)...)
	}
}

// Update submits whatever activities bring the device to the planned server and deadline, and records what Apple then reports, even when an activity failed.
func (r *OrgDeviceAssignedServerResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, prior assignedServerModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &prior)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := withTimeout(ctx, plan.Timeouts.Update, defaultUpdateTimeout, &resp.Diagnostics)
	defer cancel()
	if resp.Diagnostics.HasError() {
		return
	}

	facts, ok := r.apply(ctx, plan, &resp.Diagnostics)
	if !ok || facts.serverID == "" {
		resp.Diagnostics.Append(resp.State.Set(ctx, &prior)...)
		return
	}
	state := plan
	state.applyFacts(facts)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(setIdentity(ctx, resp.Identity, state.SerialNumber)...)
	if facts.serverID == plan.MdmServerID.ValueString() {
		resp.Diagnostics.Append(setManagedServer(ctx, resp.Private, facts.serverID)...)
	}
}

// Delete unassigns the device only if Apple still reports it on the server Terraform assigned it to (private state, else mdm_server_id). A device that is unassigned, gone, or moved elsewhere is just forgotten, and undecodable private state is an error with nothing sent.
func (r *OrgDeviceAssignedServerResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state assignedServerModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := withTimeout(ctx, state.Timeouts.Delete, defaultDeleteTimeout, &resp.Diagnostics)
	defer cancel()
	if resp.Diagnostics.HasError() {
		return
	}

	managed, diags := getManagedServer(ctx, req.Private)
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if managed == "" {
		managed = state.MdmServerID.ValueString()
	}

	serial := state.SerialNumber.ValueString()
	facts, found, err := r.readDevice(ctx, serial)
	if err != nil {
		resp.Diagnostics.AddError("Failed to read device assignment", fmt.Sprintf("Reading device %q before unassigning it failed: %v", serial, err))
		return
	}
	if !found || facts.serverID == "" {
		return
	}
	if facts.serverID != managed {
		tflog.Info(ctx, "Device was moved to another MDM server outside Terraform; leaving it there", map[string]any{"serial_number": serial, "mdm_server_id": facts.serverID, "managed_mdm_server_id": managed})
		return
	}
	if err := r.runActivity(ctx, client.OrgDeviceActivityUnassignDevices, serial, client.WithMdmServer(facts.serverID)); err != nil {
		resp.Diagnostics.AddError("Failed to unassign device", fmt.Sprintf("Unassigning device %q from MDM server %q failed: %v", serial, facts.serverID, err))
	}
}

/*
apply brings the device to the planned server and deadline, then reads it back. ok is false when the device could not be read at all.

A migration in progress is canceled first (CANCEL_MDM_MIGRATION) when no deadline is planned or the device is migrating to a different server. Then: without a deadline, a device on another server gets ASSIGN_DEVICES; with one, a device on another server gets ASSIGN_DEVICES_WITH_MDM_MIGRATION_DEADLINE, and a device migrating to the planned server gets UPDATE_MDM_MIGRATION_DEADLINE when Apple's deadline differs. Anything else (including a migration that reached SUCCESS) sends nothing. A failed activity stops there and is reported; the returned facts are what Apple reports afterwards.
*/
func (r *OrgDeviceAssignedServerResource) apply(ctx context.Context, plan assignedServerModel, diags *diag.Diagnostics) (deviceFacts, bool) {
	serial := plan.SerialNumber.ValueString()
	serverID := plan.MdmServerID.ValueString()
	deadline := ""
	if !plan.MdmMigrationDeadline.IsNull() {
		normalized, err := normalizeDeadline(plan.MdmMigrationDeadline.ValueString())
		if err != nil {
			diags.AddAttributeError(path.Root("mdm_migration_deadline"), "Invalid MDM migration deadline", err.Error())
			return deviceFacts{}, false
		}
		deadline = normalized
	}

	facts, found, err := r.readDevice(ctx, serial)
	if err != nil {
		diags.AddError("Failed to read device", fmt.Sprintf("Reading device %q failed: %v", serial, err))
		return deviceFacts{}, false
	}
	if !found {
		diags.AddError("Device not found", fmt.Sprintf("Apple Business has no device with serial number %q.", serial))
		return deviceFacts{}, false
	}

	sent := false
	step := func(summary string, activityType client.OrgDeviceActivityType, opts ...client.ActivityOption) bool {
		sent = true
		if err := r.runActivity(ctx, activityType, serial, opts...); err != nil {
			diags.AddError(summary, fmt.Sprintf("Device %q: %v", serial, err))
			return false
		}
		return true
	}

	if facts.migrating() && (deadline == "" || facts.serverID != serverID) {
		if !step("Failed to cancel MDM migration", client.OrgDeviceActivityCancelMDMMigration) {
			return r.readBack(ctx, serial, diags)
		}
		if facts, found, err = r.readDevice(ctx, serial); err != nil || !found {
			return r.readBack(ctx, serial, diags)
		}
	}

	ok := true
	switch {
	case deadline == "":
		if facts.serverID != serverID {
			ok = step("Failed to assign device to MDM server", client.OrgDeviceActivityAssignDevices, client.WithMdmServer(serverID))
		}
	case facts.serverID != serverID:
		ok = step("Failed to assign device to MDM server with a migration deadline", client.OrgDeviceActivityAssignWithMDMMigrationDeadline, client.WithMdmServer(serverID), client.WithMigrationDeadline(deadline))
	case facts.migrating() && !sameInstant(facts.deadline, types.StringValue(deadline)):
		ok = step("Failed to update MDM migration deadline", client.OrgDeviceActivityUpdateMDMMigrationDeadline, client.WithMigrationDeadline(deadline))
	}
	if !sent {
		return facts, true
	}
	if !ok {
		return r.readBack(ctx, serial, diags)
	}
	return r.confirm(ctx, serial, serverID, diags)
}

// readBack reads the device after a failed activity so state reflects what Apple reports. ok is false when that read fails too.
func (r *OrgDeviceAssignedServerResource) readBack(ctx context.Context, serial string, diags *diag.Diagnostics) (deviceFacts, bool) {
	facts, found, err := r.readDevice(ctx, serial)
	if err != nil {
		diags.AddError("Failed to read device after the activity", fmt.Sprintf("Reading device %q failed: %v", serial, err))
		return deviceFacts{}, false
	}
	if !found {
		return deviceFacts{}, false
	}
	return facts, true
}

// confirm reads the device after successful activities until Apple reports it on serverID, a few times at the poll interval, and reports an error if it never does.
func (r *OrgDeviceAssignedServerResource) confirm(ctx context.Context, serial, serverID string, diags *diag.Diagnostics) (deviceFacts, bool) {
	var facts deviceFacts
	for attempt := 1; ; attempt++ {
		var ok bool
		facts, ok = r.readBack(ctx, serial, diags)
		if !ok || facts.serverID == serverID {
			return facts, ok
		}
		if attempt == confirmAttempts {
			break
		}
		select {
		case <-ctx.Done():
			diags.AddError("Timed out confirming device assignment", fmt.Sprintf("Device %q: %v", serial, ctx.Err()))
			return facts, true
		case <-time.After(activityPollInterval):
		}
	}
	on := "no MDM server"
	if facts.serverID != "" {
		on = fmt.Sprintf("MDM server %q", facts.serverID)
	}
	diags.AddError("Device assignment not confirmed", fmt.Sprintf("The activity for device %q completed successfully, but Apple still reports it on %s instead of %q.", serial, on, serverID))
	return facts, true
}

// runActivity submits one activity for the device and waits for it until ctx is done.
func (r *OrgDeviceAssignedServerResource) runActivity(ctx context.Context, activityType client.OrgDeviceActivityType, serial string, opts ...client.ActivityOption) error {
	activity, err := r.client.CreateOrgDeviceActivity(ctx, activityType, []string{serial}, opts...)
	if err != nil {
		return fmt.Errorf("submitting %s failed: %w", activityType, err)
	}
	tflog.Debug(ctx, "Submitted organization device activity", map[string]any{"activity_id": activity.ID, "activity_type": string(activityType), "serial_number": serial})
	if _, err := r.client.WaitForOrgDeviceActivity(ctx, activity.ID, activityPollInterval); err != nil {
		return fmt.Errorf("%s: %w", activityType, err)
	}
	return nil
}

// readDevice reads the device's migration attributes and its assigned server. found is false when the device is not in the organization; an unassigned device is found with an empty serverID.
func (r *OrgDeviceAssignedServerResource) readDevice(ctx context.Context, serial string) (deviceFacts, bool, error) {
	device, err := r.client.GetOrgDevice(ctx, serial, nil)
	if err != nil {
		if client.IsNotFound(err) {
			return deviceFacts{}, false, nil
		}
		return deviceFacts{}, false, err
	}
	facts := deviceFacts{
		capable:  device.Attributes.IsMdmMigrationCapable,
		status:   device.Attributes.MdmMigrationStatus,
		deadline: device.Attributes.MdmMigrationDeadlineDateTime,
	}
	assigned, err := r.client.GetOrgDeviceAssignedServerID(ctx, serial)
	if err != nil {
		if client.IsNotFound(err) {
			return facts, true, nil
		}
		return deviceFacts{}, false, err
	}
	facts.serverID = assigned.ID
	return facts, true, nil
}

func setIdentity(ctx context.Context, identity *tfsdk.ResourceIdentity, serial types.String) diag.Diagnostics {
	if identity == nil {
		return nil
	}
	return identity.Set(ctx, assignedServerIdentityModel{SerialNumber: serial})
}
