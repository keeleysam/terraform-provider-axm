// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package configuration

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/neilmartin83/terraform-provider-axm/internal/client"
	"github.com/neilmartin83/terraform-provider-axm/internal/common"
)

// Create creates a new Configuration.
func (r *ConfigurationResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan ConfigurationModel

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

	request := client.ConfigurationCreateRequest{
		Data: client.ConfigurationCreateRequestData{
			Type: configurationResourceType,
			Attributes: client.ConfigurationCreateRequestAttributes{
				Type:                   customSettingType,
				Name:                   plan.Name.ValueString(),
				ConfiguredForPlatforms: common.StringsFromSet[client.ConfigurationPlatform](plan.ConfiguredForPlatforms),
				CustomSettingsValues: client.CustomSettingsValues{
					ConfigurationProfile: plan.ConfigurationProfile.ValueString(),
					Filename:             plan.Filename.ValueString(),
				},
			},
		},
	}

	configuration, err := r.client.CreateConfiguration(createCtx, request)
	if err != nil {
		resp.Diagnostics.AddError("Failed to create Configuration", err.Error())
		return
	}

	state := plan
	if err := r.readConfigurationInto(createCtx, configuration.ID, &state); err != nil {
		resp.Diagnostics.AddError("Failed to read Configuration", fmt.Sprintf("Apple created configuration %s, but reading it back failed: %s. It is recorded in state from the create response so it is not orphaned.", configuration.ID, err))
		if err := applyConfiguration(configuration, &state); err != nil {
			state.ID = types.StringValue(configuration.ID)
		}
	}

	state.Timeouts = ensureConfigurationTimeouts(state.Timeouts)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	if resp.Identity != nil {
		resp.Diagnostics.Append(resp.Identity.Set(ctx, configurationIdentityModel{ID: state.ID})...)
	}
}

// Read refreshes the Configuration state.
func (r *ConfigurationResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state ConfigurationModel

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

	configuration, err := r.client.GetConfiguration(readCtx, state.ID.ValueString(), nil)
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Failed to read Configuration", err.Error())
		return
	}

	if err := applyConfiguration(configuration, &state); err != nil {
		resp.Diagnostics.AddError("Failed to read Configuration", err.Error())
		return
	}

	if resp.Identity != nil {
		identity := configurationIdentityModel{
			ID: state.ID,
		}
		resp.Diagnostics.Append(resp.Identity.Set(ctx, identity)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	state.Timeouts = ensureConfigurationTimeouts(state.Timeouts)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update updates an existing Configuration. When only timeouts changed it sends nothing to Apple and keeps every other attribute from state, matching the plan ModifyPlan produced. filename and configured_for_platforms are sent only when they are set in config.
func (r *ConfigurationResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state, config ConfigurationModel

	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	if appleFieldsUnchanged(plan, state) {
		newState := state
		newState.Timeouts = ensureConfigurationTimeouts(plan.Timeouts)
		resp.Diagnostics.Append(resp.State.Set(ctx, &newState)...)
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

	// filename and configured_for_platforms are sent only when set in config: when omitted they are not managed, and the plan holds Apple's values only to avoid a diff.
	name := plan.Name.ValueString()
	customSettings := client.CustomSettingsValues{
		ConfigurationProfile: plan.ConfigurationProfile.ValueString(),
	}
	if !config.Filename.IsNull() {
		customSettings.Filename = plan.Filename.ValueString()
	}
	var platforms []client.ConfigurationPlatform
	if !config.ConfiguredForPlatforms.IsNull() {
		platforms = platformsForUpdate(plan.ConfiguredForPlatforms)
	}

	updateRequest := client.ConfigurationUpdateRequest{
		Data: client.ConfigurationUpdateRequestData{
			Type: configurationResourceType,
			ID:   state.ID.ValueString(),
			Attributes: client.ConfigurationUpdateRequestAttributes{
				Name:                   &name,
				ConfiguredForPlatforms: platforms,
				CustomSettingsValues:   &customSettings,
			},
		},
	}

	if _, err := r.client.UpdateConfiguration(updateCtx, updateRequest); err != nil {
		resp.Diagnostics.AddError("Failed to update Configuration", err.Error())
		return
	}

	newState := plan
	if err := r.readConfigurationInto(updateCtx, state.ID.ValueString(), &newState); err != nil {
		resp.Diagnostics.AddError("Failed to read Configuration", err.Error())
		return
	}

	if resp.Identity != nil {
		identity := configurationIdentityModel{
			ID: newState.ID,
		}
		resp.Diagnostics.Append(resp.Identity.Set(ctx, identity)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	newState.Timeouts = ensureConfigurationTimeouts(newState.Timeouts)
	resp.Diagnostics.Append(resp.State.Set(ctx, &newState)...)
}

// Delete removes a Configuration.
func (r *ConfigurationResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state ConfigurationModel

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

	if err := r.client.DeleteConfiguration(deleteCtx, state.ID.ValueString()); err != nil {
		if client.IsNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Failed to delete Configuration", err.Error())
		return
	}
}

// readConfigurationInto fetches the Configuration and writes Apple's values into state.
func (r *ConfigurationResource) readConfigurationInto(ctx context.Context, configurationID string, state *ConfigurationModel) error {
	configuration, err := r.client.GetConfiguration(ctx, configurationID, nil)
	if err != nil {
		return err
	}
	return applyConfiguration(configuration, state)
}

// applyConfiguration writes the attributes of a Configuration returned by Apple into state. The framework keeps the prior configuration_profile text when Apple's is the same property list (see plistType).
func applyConfiguration(configuration *client.Configuration, state *ConfigurationModel) error {
	state.ID = types.StringValue(configuration.ID)
	state.Name = types.StringValue(configuration.Attributes.Name)
	state.Type = types.StringValue(string(configuration.Attributes.Type))
	state.CreatedDateTime = types.StringValue(configuration.Attributes.CreatedDateTime)
	state.UpdatedDateTime = types.StringValue(configuration.Attributes.UpdatedDateTime)

	platformSet, diags := common.StringsToSet(configuration.Attributes.ConfiguredForPlatforms)
	if diags.HasError() {
		return fmt.Errorf("failed to build configured_for_platforms set")
	}
	state.ConfiguredForPlatforms = platformSet

	if configuration.Attributes.CustomSettingsValues != nil {
		state.ConfigurationProfile = newPlistValue(configuration.Attributes.CustomSettingsValues.ConfigurationProfile)
		state.Filename = types.StringValue(configuration.Attributes.CustomSettingsValues.Filename)
	} else {
		state.ConfigurationProfile = plistNull()
		state.Filename = types.StringNull()
	}
	return nil
}

// platformsForUpdate returns the planned platforms for a PATCH: nil (not sent) when unknown or null, and a non-nil slice otherwise so that an empty set is sent as [] and clears them.
func platformsForUpdate(set types.Set) []client.ConfigurationPlatform {
	if set.IsNull() || set.IsUnknown() {
		return nil
	}
	return append([]client.ConfigurationPlatform{}, common.StringsFromSet[client.ConfigurationPlatform](set)...)
}
