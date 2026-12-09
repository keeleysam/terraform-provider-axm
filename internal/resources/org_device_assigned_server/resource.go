// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package org_device_assigned_server

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"

	"github.com/neilmartin83/terraform-provider-axm/internal/client"
	"github.com/neilmartin83/terraform-provider-axm/internal/common"
)

var (
	_ resource.Resource                = &OrgDeviceAssignedServerResource{}
	_ resource.ResourceWithConfigure   = &OrgDeviceAssignedServerResource{}
	_ resource.ResourceWithIdentity    = &OrgDeviceAssignedServerResource{}
	_ resource.ResourceWithImportState = &OrgDeviceAssignedServerResource{}
	_ resource.ResourceWithModifyPlan  = &OrgDeviceAssignedServerResource{}
)

const (
	defaultCreateTimeout = 10 * time.Minute
	defaultUpdateTimeout = 10 * time.Minute
	defaultDeleteTimeout = 10 * time.Minute
)

// NewOrgDeviceAssignedServerResource returns the axm_org_device_assigned_server resource.
func NewOrgDeviceAssignedServerResource() resource.Resource {
	return &OrgDeviceAssignedServerResource{}
}

/*
OrgDeviceAssignedServerResource manages one device's assignment to an MDM server.

Apple has no writable assignment object: the relationship is read at GET /v1/orgDevices/{serial}/relationships/assignedServer and changed only by an orgDeviceActivity, which the resource submits and waits for. It never sends RELEASE_DEVICES.
*/
type OrgDeviceAssignedServerResource struct {
	client *client.Client
}

func (r *OrgDeviceAssignedServerResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_org_device_assigned_server"
}

func (r *OrgDeviceAssignedServerResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages which MDM server a device in Apple Business Manager is assigned to: the device's `assignedServer` relationship. Apple has no assignment object to create or delete, so the provider changes the relationship by submitting an organization device activity (`ASSIGN_DEVICES`, `UNASSIGN_DEVICES` or one of the MDM migration activities) and waits for it to finish. A failed or partly failed activity is an error, and state records what Apple then reports. Destroying the resource unassigns the device only if it is still on `mdm_server_id`; a device moved elsewhere outside Terraform is left where it is. Devices are never released from the organization.\n\nEach resource submits its own activity, so assigning very large fleets is better done outside Terraform, for example by the MDM or a reconciler.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "The device's serial number.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"serial_number": schema.StringAttribute{
				Required:      true,
				Description:   "The device's serial number (its orgDevices ID). Changing it replaces the resource.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
				Validators:    []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"mdm_server_id": schema.StringAttribute{
				Required:    true,
				Description: "The ID of the MDM server the device is assigned to, for example `axm_mdm_server.example.id`. Changing it reassigns the device with one activity. A device on a different server in Apple Business Manager shows as drift.",
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"mdm_migration_deadline": schema.StringAttribute{
				Optional:    true,
				Description: "RFC 3339 deadline for migrating the device to `mdm_server_id` from the MDM server it is on now, at most 90 days ahead. A device on another server is assigned with `ASSIGN_DEVICES_WITH_MDM_MIGRATION_DEADLINE`, and Apple must report it as `isMdmMigrationCapable` or planning fails. Changing the deadline while the migration is in progress sends `UPDATE_MDM_MIGRATION_DEADLINE`. Removing it then sends `CANCEL_MDM_MIGRATION`, after which a device Apple reports on another server is assigned with `ASSIGN_DEVICES`; to abort a migration and keep the device on its old server, set `mdm_server_id` back to that server as well. Once `mdm_migration_status` is `SUCCESS` the configured deadline is kept and no longer compared with Apple's, so it causes no drift and changing it sends nothing. Without a deadline, a device on another server is simply reassigned with `ASSIGN_DEVICES`, which is Apple's behavior. A deadline in the past makes the device migrate as soon as it gets the request, and a deadline moved earlier is honored as well; in both cases the user cannot postpone the migration, and the plan warns about it.",
				Validators:  []validator.String{validMigrationDeadline()},
			},
			"mdm_migration_status": schema.StringAttribute{
				Computed:    true,
				Description: "The device's MDM migration status as Apple reports it: `REQUESTED`, `STARTED`, `SUCCESS` or `FAILED`, or null when no migration was requested.",
			},
			"timeouts": timeouts.Attributes(ctx, timeouts.Opts{
				Create: true,
				Read:   true,
				Update: true,
				Delete: true,
			}),
		},
	}
}

func (r *OrgDeviceAssignedServerResource) IdentitySchema(ctx context.Context, req resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			"serial_number": identityschema.StringAttribute{
				Description:       "The device's serial number.",
				RequiredForImport: true,
			},
		},
	}
}

func (r *OrgDeviceAssignedServerResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	c, diags := common.ConfigureClient(req.ProviderData, "Resource")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.client = c
}

// ImportState imports by serial number, given as the import ID or as the identity's serial_number.
func (r *OrgDeviceAssignedServerResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("serial_number"), path.Root("serial_number"), req, resp)
}

/*
ModifyPlan sets id to the serial number at create, warns about a migration deadline that is in the past or moved earlier (the user cannot postpone either), and refuses a migration deadline Apple could not honor.

The device is looked up only when a deadline is about to be sent (at create, or when the deadline or server changes). If it is on another server, not migrating, and Apple reports isMdmMigrationCapable false, the plan fails: ASSIGN_DEVICES_WITH_MDM_MIGRATION_DEADLINE would fail for it. A device already migrating is not checked, since Apple may report it as not capable while the migration runs.
*/
func (r *OrgDeviceAssignedServerResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.Plan.Raw.IsNull() {
		return
	}
	creating := req.State.Raw.IsNull()

	var plan, state assignedServerModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if !creating {
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	}
	if resp.Diagnostics.HasError() {
		return
	}

	if creating && !plan.SerialNumber.IsUnknown() {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("id"), plan.SerialNumber)...)
	}

	deadline := plan.MdmMigrationDeadline
	if deadline.IsNull() || deadline.IsUnknown() {
		return
	}
	if !creating && deadline.Equal(state.MdmMigrationDeadline) && plan.MdmServerID.Equal(state.MdmServerID) {
		return
	}
	if creating || state.MdmMigrationStatus.ValueString() != "SUCCESS" {
		if summary, detail := deadlineWarning(deadline.ValueString(), state.MdmMigrationDeadline.ValueString(), time.Now()); summary != "" {
			resp.Diagnostics.AddAttributeWarning(path.Root("mdm_migration_deadline"), summary, detail)
		}
	}
	if r.client == nil || plan.SerialNumber.IsUnknown() || plan.MdmServerID.IsUnknown() {
		return
	}

	readCtx, cancel, diags := common.ResolveReadTimeout(ctx, plan.Timeouts, common.DefaultReadTimeout)
	resp.Diagnostics.Append(diags...)
	defer cancel()
	if resp.Diagnostics.HasError() {
		return
	}

	serial := plan.SerialNumber.ValueString()
	serverID := plan.MdmServerID.ValueString()
	facts, found, err := r.readDevice(readCtx, serial)
	switch {
	case err != nil:
		resp.Diagnostics.AddError("Could not check MDM migration eligibility", fmt.Sprintf("Looking up device %q to check mdm_migration_deadline failed: %v", serial, err))
	case !found:
		resp.Diagnostics.AddAttributeError(path.Root("serial_number"), "Device not found", fmt.Sprintf("Apple Business has no device with serial number %q.", serial))
	case facts.serverID != serverID && !facts.migrating() && !facts.capable:
		on := "is not assigned to any MDM server"
		if facts.serverID != "" {
			on = fmt.Sprintf("is on MDM server %q", facts.serverID)
		}
		resp.Diagnostics.AddAttributeError(
			path.Root("mdm_migration_deadline"),
			"Device cannot be migrated",
			fmt.Sprintf("Device %q %s and Apple reports isMdmMigrationCapable false, so it cannot be migrated to MDM server %q with a deadline. Remove mdm_migration_deadline to reassign it with ASSIGN_DEVICES instead.", serial, on, serverID),
		)
	}
}
