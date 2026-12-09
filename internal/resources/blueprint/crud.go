// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package blueprint

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/neilmartin83/terraform-provider-axm/internal/client"
	"github.com/neilmartin83/terraform-provider-axm/internal/common"
)

// readBackDelays are the waits between the GETs that read a blueprint's relationships back after a write, to ride out Apple's short read-after-write lag.
var readBackDelays = []time.Duration{500 * time.Millisecond, time.Second, 2 * time.Second, 4 * time.Second}

// relationshipSet pairs a relationship name with the model field holding its member IDs.
type relationshipSet struct {
	name string
	set  *types.Set
}

// relationshipSets returns the model's six relationship sets in API order.
func (m *BlueprintModel) relationshipSets() []relationshipSet {
	return []relationshipSet{
		{relationshipApps, &m.AppIDs},
		{relationshipConfigurations, &m.ConfigurationIDs},
		{relationshipPackages, &m.PackageIDs},
		{relationshipOrgDevices, &m.OrgDeviceIDs},
		{relationshipUsers, &m.UserIDs},
		{relationshipUserGroups, &m.UserGroupIDs},
	}
}

// managed reports whether a relationship set is managed by Terraform, which is the case when it is written in config (and so not null in plan or state).
func managed(s types.Set) bool {
	return !s.IsNull()
}

// ModifyPlan enforces Apple's create rules: a blueprint needs at least one member (org_device_ids, user_ids or user_group_ids) and at least one app, package or configuration. Unknown sets pass, since they may hold entries at apply.
func (r *BlueprintResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if !req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	var config BlueprintModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if !mayHaveEntries(config.OrgDeviceIDs, config.UserIDs, config.UserGroupIDs) {
		resp.Diagnostics.AddAttributeError(
			pathOrgDeviceIDs,
			"Blueprint has no members",
			"Apple only creates a blueprint that has at least one member. Set at least one of org_device_ids, user_ids or user_group_ids to a non-empty list.",
		)
	}
	if !mayHaveEntries(config.AppIDs, config.PackageIDs, config.ConfigurationIDs) {
		resp.Diagnostics.AddAttributeError(
			pathAppIDs,
			"Blueprint has no apps, packages or configurations",
			"Apple only creates a blueprint that has at least one app, package or configuration. Set at least one of app_ids, package_ids or configuration_ids to a non-empty list.",
		)
	}
}

// mayHaveEntries reports whether any of sets is unknown or has at least one element.
func mayHaveEntries(sets ...types.Set) bool {
	for _, s := range sets {
		if s.IsUnknown() || (!s.IsNull() && len(s.Elements()) > 0) {
			return true
		}
	}
	return false
}

// Create creates a new blueprint, carrying the managed relationships inline.
func (r *BlueprintResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan BlueprintModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}

	createTimeout := defaultCreateTimeout
	if !plan.Timeouts.IsNull() && !plan.Timeouts.IsUnknown() {
		configuredTimeout, timeoutDiags := plan.Timeouts.Create(ctx, defaultCreateTimeout)
		resp.Diagnostics.Append(timeoutDiags...)
		if resp.Diagnostics.HasError() {
			return
		}
		createTimeout = configuredTimeout
	}

	createCtx, cancel := context.WithTimeout(ctx, createTimeout)
	defer cancel()

	request := client.BlueprintCreateRequest{
		Data: client.BlueprintCreateRequestData{
			Type: blueprintResourceType,
			Attributes: client.BlueprintCreateAttributes{
				Name:        plan.Name.ValueString(),
				Description: plan.Description.ValueString(),
			},
			Relationships: buildBlueprintRelationshipsRequest(plan),
		},
	}

	blueprint, err := r.client.CreateBlueprint(createCtx, request)
	if err != nil {
		resp.Diagnostics.AddError("Failed to create Blueprint", err.Error())
		return
	}

	state := plan
	state.ID = types.StringValue(blueprint.ID)
	applyBlueprintAttributes(blueprint, &state)
	state.Timeouts = ensureBlueprintTimeouts(state.Timeouts)

	r.setIdentity(ctx, state.ID, resp.Identity, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	resp.Diagnostics.Append(r.readBack(createCtx, &state, plan)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Read refreshes the blueprint's attributes and the relationship sets it manages. Sets that are null in state are not managed and are not read.
func (r *BlueprintResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state BlueprintModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	readCtx, cancel, timeoutDiags := common.ResolveReadTimeout(ctx, state.Timeouts, common.DefaultReadTimeout)
	resp.Diagnostics.Append(timeoutDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	defer cancel()

	if err := r.refreshBlueprintAttributes(readCtx, state.ID.ValueString(), &state); err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Failed to read Blueprint", err.Error())
		return
	}

	if err := r.populateRelationshipSets(readCtx, state.ID.ValueString(), &state, true); err != nil {
		resp.Diagnostics.AddError("Failed to read Blueprint relationships", err.Error())
		return
	}

	r.setIdentity(ctx, state.ID, resp.Identity, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	state.Timeouts = ensureBlueprintTimeouts(state.Timeouts)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update sends a changed name or description, and makes every relationship set written in config the complete list for that relationship. A description left out of config is cleared by sending an empty string, which is how Apple stores no description. Sets not in config are never sent.
func (r *BlueprintResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state BlueprintModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	updateTimeout := defaultUpdateTimeout
	if !plan.Timeouts.IsNull() && !plan.Timeouts.IsUnknown() {
		configuredTimeout, timeoutDiags := plan.Timeouts.Update(ctx, defaultUpdateTimeout)
		resp.Diagnostics.Append(timeoutDiags...)
		if resp.Diagnostics.HasError() {
			return
		}
		updateTimeout = configuredTimeout
	}

	updateCtx, cancel := context.WithTimeout(ctx, updateTimeout)
	defer cancel()

	attrs := &client.BlueprintUpdateAttributes{}
	if !plan.Name.Equal(state.Name) {
		attrs.Name = plan.Name.ValueStringPointer()
	}
	if !plan.Description.Equal(state.Description) {
		description := plan.Description.ValueString()
		attrs.Description = &description
	}
	if attrs.Name != nil || attrs.Description != nil {
		updateRequest := client.BlueprintUpdateRequest{
			Data: client.BlueprintUpdateRequestData{
				Type:       blueprintResourceType,
				ID:         state.ID.ValueString(),
				Attributes: attrs,
			},
		}

		if _, err := r.client.UpdateBlueprint(updateCtx, updateRequest); err != nil {
			resp.Diagnostics.AddError("Failed to update Blueprint", err.Error())
			return
		}
	}

	if err := r.updateBlueprintRelationships(updateCtx, state, plan); err != nil {
		resp.Diagnostics.AddError("Failed to update Blueprint relationships", err.Error())
		return
	}

	newState := plan
	newState.ID = state.ID
	resp.Diagnostics.Append(r.readBack(updateCtx, &newState, plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.refreshBlueprintAttributes(updateCtx, state.ID.ValueString(), &newState); err != nil {
		resp.Diagnostics.AddError("Failed to read Blueprint", err.Error())
		return
	}

	r.setIdentity(ctx, newState.ID, resp.Identity, &resp.Diagnostics)
	if resp.Diagnostics.HasError() {
		return
	}

	newState.Timeouts = ensureBlueprintTimeouts(newState.Timeouts)
	resp.Diagnostics.Append(resp.State.Set(ctx, &newState)...)
}

// Delete removes a Blueprint.
func (r *BlueprintResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state BlueprintModel

	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}

	deleteTimeout := defaultDeleteTimeout
	if !state.Timeouts.IsNull() && !state.Timeouts.IsUnknown() {
		configuredTimeout, timeoutDiags := state.Timeouts.Delete(ctx, defaultDeleteTimeout)
		resp.Diagnostics.Append(timeoutDiags...)
		if resp.Diagnostics.HasError() {
			return
		}
		deleteTimeout = configuredTimeout
	}

	deleteCtx, cancel := context.WithTimeout(ctx, deleteTimeout)
	defer cancel()

	if err := r.client.DeleteBlueprint(deleteCtx, state.ID.ValueString()); err != nil {
		if client.IsNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Failed to delete Blueprint", err.Error())
		return
	}
}

// setIdentity records the resource identity when the client supports identities.
func (r *BlueprintResource) setIdentity(ctx context.Context, id types.String, identity *tfsdk.ResourceIdentity, diags *diag.Diagnostics) {
	if identity == nil {
		return
	}
	diags.Append(identity.Set(ctx, blueprintIdentityModel{ID: id})...)
}

// refreshBlueprintAttributes reads the blueprint from the API and sets its attributes on state. Relationship sets are not refreshed here.
func (r *BlueprintResource) refreshBlueprintAttributes(ctx context.Context, blueprintID string, state *BlueprintModel) error {
	blueprint, err := r.client.GetBlueprint(ctx, blueprintID, nil)
	if err != nil {
		return err
	}

	state.ID = types.StringValue(blueprint.ID)
	applyBlueprintAttributes(blueprint, state)

	tflog.Debug(ctx, "Read blueprint attributes", map[string]any{
		"blueprint_id": blueprintID,
	})

	return nil
}

// applyBlueprintAttributes sets the attribute fields on state from a blueprint response.
func applyBlueprintAttributes(blueprint *client.Blueprint, state *BlueprintModel) {
	state.Name = types.StringValue(blueprint.Attributes.Name)
	state.Description = types.StringPointerValue(common.StringPointerOrNil(blueprint.Attributes.Description))
	state.Status = types.StringValue(string(blueprint.Attributes.Status))
	state.AppLicenseDeficient = common.BoolPointerToBoolValue(blueprint.Attributes.AppLicenseDeficient)
	state.CreatedDateTime = types.StringValue(blueprint.Attributes.CreatedDateTime)
	state.UpdatedDateTime = types.StringValue(blueprint.Attributes.UpdatedDateTime)
}

// populateRelationshipSets reads relationships from the API into state. With onlyManaged it reads only the sets that are not null in state and leaves the others null; otherwise it reads all six.
func (r *BlueprintResource) populateRelationshipSets(ctx context.Context, blueprintID string, state *BlueprintModel, onlyManaged bool) error {
	for _, rs := range state.relationshipSets() {
		if onlyManaged && !managed(*rs.set) {
			continue
		}
		ids, err := r.client.GetBlueprintRelationshipIDs(ctx, blueprintID, rs.name)
		if err != nil {
			return fmt.Errorf("reading %s: %w", rs.name, err)
		}
		set, diags := common.StringsToSet(ids)
		if diags.HasError() {
			return fmt.Errorf("building %s set", rs.name)
		}
		*rs.set = set
	}
	return nil
}

/*
readBack is the final GET after a write: it reads each relationship set managed by want into state and, while any differs from want, waits and reads again (readBackDelays), because Apple's relationship GETs can briefly return the members from before a write.

If a set still differs after the last attempt, state keeps the value from want, since Apple accepted the write, and a warning says so; the next refresh shows any real difference as drift.
*/
func (r *BlueprintResource) readBack(ctx context.Context, state *BlueprintModel, want BlueprintModel) diag.Diagnostics {
	var diags diag.Diagnostics
	blueprintID := state.ID.ValueString()
	wantSets := want.relationshipSets()
	stateSets := state.relationshipSets()

	pending := map[int]bool{}
	for i, rs := range wantSets {
		if managed(*rs.set) {
			pending[i] = true
		} else {
			*stateSets[i].set = types.SetNull(types.StringType)
		}
	}

	for attempt := 0; len(pending) > 0; attempt++ {
		for i := range pending {
			ids, err := r.client.GetBlueprintRelationshipIDs(ctx, blueprintID, wantSets[i].name)
			if err != nil {
				diags.AddError("Failed to read blueprint relationships", fmt.Sprintf("reading %s: %s", wantSets[i].name, err))
				return diags
			}
			if sameIDs(ids, common.SetToStrings(*wantSets[i].set)) {
				*stateSets[i].set = *wantSets[i].set
				delete(pending, i)
			}
		}
		if len(pending) == 0 || attempt == len(readBackDelays) {
			break
		}
		tflog.Debug(ctx, "Blueprint relationships not yet updated, reading again", map[string]any{"blueprint_id": blueprintID, "attempt": attempt + 1})
		select {
		case <-ctx.Done():
			diags.AddError("Failed to read blueprint relationships", ctx.Err().Error())
			return diags
		case <-time.After(readBackDelays[attempt]):
		}
	}

	if len(pending) > 0 {
		var names []string
		for i := range pending {
			*stateSets[i].set = *wantSets[i].set
			names = append(names, wantSets[i].name)
		}
		slices.Sort(names)
		diags.AddWarning(
			"Blueprint relationships not yet visible",
			fmt.Sprintf("Apple accepted the changes to blueprint %s, but its %s relationships still read back with the old members. State records the configured members; if Apple does not catch up, the next plan shows the difference. Apple also silently drops IDs it does not recognize, so if the difference stays, check that every ID exists.", blueprintID, strings.Join(names, ", ")),
		)
	}
	return diags
}

// sameIDs reports whether two ID lists hold the same IDs, ignoring order and duplicates.
func sameIDs(a, b []string) bool {
	a = slices.Compact(slices.Sorted(slices.Values(a)))
	b = slices.Compact(slices.Sorted(slices.Values(b)))
	return slices.Equal(a, b)
}

// buildBlueprintRelationshipsRequest returns the create request's relationships: every managed set with members. Unmanaged and empty sets are left out.
func buildBlueprintRelationshipsRequest(plan BlueprintModel) *client.BlueprintRelationshipsRequest {
	relationships := &client.BlueprintRelationshipsRequest{}
	used := false

	for _, rs := range plan.relationshipSets() {
		if !managed(*rs.set) || rs.set.IsUnknown() {
			continue
		}
		ids := common.SetToStrings(*rs.set)
		if len(ids) == 0 {
			continue
		}
		data := &client.BlueprintRelationshipData{Data: buildRelationshipData(rs.name, ids)}
		switch rs.name {
		case relationshipApps:
			relationships.Apps = data
		case relationshipConfigurations:
			relationships.Configurations = data
		case relationshipPackages:
			relationships.Packages = data
		case relationshipOrgDevices:
			relationships.OrgDevices = data
		case relationshipUsers:
			relationships.Users = data
		case relationshipUserGroups:
			relationships.UserGroups = data
		}
		used = true
	}

	if !used {
		return nil
	}
	return relationships
}

/*
updateBlueprintRelationships makes each relationship set written in config (non-null in plan) the complete member list, adding and removing through the relationship endpoints. Sets that are null in plan are not managed and get no request at all.

The current members come from prior state, which the refresh before the plan read from Apple. When prior state has no value for a set (it was just added to config, or the resource was just imported) they are read from Apple first.
*/
func (r *BlueprintResource) updateBlueprintRelationships(ctx context.Context, oldState, plan BlueprintModel) error {
	blueprintID := oldState.ID.ValueString()
	oldSets := oldState.relationshipSets()

	for i, rs := range plan.relationshipSets() {
		if !managed(*rs.set) || rs.set.IsUnknown() {
			continue
		}
		var current []string
		if managed(*oldSets[i].set) {
			current = common.SetToStrings(*oldSets[i].set)
		} else {
			ids, err := r.client.GetBlueprintRelationshipIDs(ctx, blueprintID, rs.name)
			if err != nil {
				return fmt.Errorf("reading %s: %w", rs.name, err)
			}
			current = ids
		}
		toAdd, toRemove := diffIDs(current, common.SetToStrings(*rs.set))
		if err := r.updateBlueprintRelationship(ctx, blueprintID, rs.name, rs.name, toAdd, toRemove); err != nil {
			return fmt.Errorf("updating %s: %w", rs.name, err)
		}
	}

	return nil
}
