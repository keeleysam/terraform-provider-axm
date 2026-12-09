// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package configuration

import (
	"context"
	"regexp"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/neilmartin83/terraform-provider-axm/internal/client"
	"github.com/neilmartin83/terraform-provider-axm/internal/common"
)

const (
	configurationResourceType = "configurations"
	customSettingType         = "CUSTOM_SETTING"
	defaultCreateTimeout      = 10 * time.Minute
	defaultUpdateTimeout      = 10 * time.Minute
	defaultDeleteTimeout      = 10 * time.Minute
)

// mobileconfigSuffix matches the file names Apple accepts for a configuration profile.
var mobileconfigSuffix = regexp.MustCompile(`\.mobileconfig$`)

var _ resource.Resource = &ConfigurationResource{}
var _ resource.ResourceWithIdentity = &ConfigurationResource{}
var _ resource.ResourceWithImportState = &ConfigurationResource{}
var _ resource.ResourceWithModifyPlan = &ConfigurationResource{}

// NewConfigurationResource returns a new resource for managing Configurations.
func NewConfigurationResource() resource.Resource {
	return &ConfigurationResource{}
}

// ConfigurationResource implements the Terraform resource for Configurations.
type ConfigurationResource struct {
	client *client.Client
}

func (r *ConfigurationResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_configuration"
}

func (r *ConfigurationResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a custom setting Configuration (a configuration profile) in Apple Business. Only `CUSTOM_SETTING` Configurations can be created or changed through the API; Apple's other Configuration types are read-only. Requires `scope = \"business.api\"` (Apple Business only).",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "The Configuration's ID, assigned by Apple.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "The Configuration's name.",
			},
			"type": schema.StringAttribute{
				Computed:      true,
				Description:   "The Configuration's type, always `CUSTOM_SETTING` for a Configuration this resource manages.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"configured_for_platforms": schema.SetAttribute{
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
				Description: "Platforms the Configuration targets: `PLATFORM_MACOS`, `PLATFORM_IOS` (iOS and iPadOS), `PLATFORM_TVOS` or `PLATFORM_VISIONOS`. The profile must be valid on every platform listed. When omitted at create, Apple works the platforms out from the profile's payloads. When omitted, Terraform never sends or compares this value, so changes made in Apple Business are kept. This is an exception to the rule that fields on the object itself are managed: Apple detects platforms only at create and has no way to detect them again on update. An empty set sends an empty list, whose effect Apple does not document.",
				Validators: []validator.Set{
					setvalidator.ValueStringsAre(stringvalidator.OneOf(
						string(client.ConfigurationPlatformMacOS),
						string(client.ConfigurationPlatformIOS),
						string(client.ConfigurationPlatformTvOS),
						string(client.ConfigurationPlatformVisionOS),
					)),
				},
				PlanModifiers: []planmodifier.Set{setplanmodifier.UseStateForUnknown()},
			},
			"configuration_profile": schema.StringAttribute{
				Required:      true,
				CustomType:    plistType{},
				Description:   "The configuration profile in Apple property list (.plist) XML format. Apple validates it and refuses a profile that is not valid on every platform the Configuration targets. Apple may return the profile reformatted; differences in whitespace, key order or header that leave the property list unchanged are not drift. The profile is stored in state and shown in plans, so keep secrets such as Wi-Fi passwords out of it or treat state as sensitive.",
				PlanModifiers: []planmodifier.String{keepEquivalentPlist{}},
			},
			"filename": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "The profile's file name, which must end in `.mobileconfig` (for example `Settings.mobileconfig`). When omitted at create, Apple generates one from the Configuration's ID. When omitted, Terraform never sends or compares this value, so changes made in Apple Business are kept.",
				Validators: []validator.String{
					stringvalidator.RegexMatches(mobileconfigSuffix, "must end in .mobileconfig, as Apple requires"),
				},
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"created_date_time": schema.StringAttribute{
				Computed:      true,
				Description:   "When the Configuration was created.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"updated_date_time": schema.StringAttribute{
				Computed:    true,
				Description: "When the Configuration was last updated.",
			},
			"timeouts": timeouts.Attributes(ctx, timeouts.Opts{
				Create:            true,
				Read:              true,
				Update:            true,
				Delete:            true,
				CreateDescription: "How long to wait for the create, as a duration such as \"30s\" or \"2h45m\". Defaults to 10 minutes.",
				ReadDescription:   "How long to wait for a read, as a duration such as \"30s\" or \"2h45m\". Defaults to 10 minutes.",
				UpdateDescription: "How long to wait for an update, as a duration such as \"30s\" or \"2h45m\". Defaults to 10 minutes.",
				DeleteDescription: "How long to wait for the delete, as a duration such as \"30s\" or \"2h45m\". Defaults to 10 minutes.",
			}),
		},
	}
}

func (r *ConfigurationResource) IdentitySchema(ctx context.Context, req resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			"id": identityschema.StringAttribute{
				Description:       "The Configuration's ID, assigned by Apple.",
				RequiredForImport: true,
			},
		},
	}
}

func (r *ConfigurationResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	c, diags := common.ConfigureClient(req.ProviderData, "Resource")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if c != nil && !common.RequireBusinessScope(c, &resp.Diagnostics, "axm_configuration resource") {
		return
	}
	r.client = c
}

func (r *ConfigurationResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("id"), path.Root("id"), req, resp)
}

// ModifyPlan keeps updated_date_time from state when nothing sent to Apple changes. The framework marks it unknown before attribute plan modifiers run whenever the raw plan differs from state, which happens when keepEquivalentPlist swaps a reformatted profile back to the state value, so without this an equivalent profile would still plan an update.
func (r *ConfigurationResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	if req.State.Raw.IsNull() || req.Plan.Raw.IsNull() {
		return
	}
	var plan, state ConfigurationModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if appleFieldsUnchanged(plan, state) {
		resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("updated_date_time"), state.UpdatedDateTime)...)
	}
}

// appleFieldsUnchanged reports whether plan sends nothing new to Apple: every attribute in the PATCH body equals state. Only timeouts may differ.
func appleFieldsUnchanged(plan, state ConfigurationModel) bool {
	return plan.Name.Equal(state.Name) && plan.Filename.Equal(state.Filename) && plan.ConfigurationProfile.Equal(state.ConfigurationProfile) && plan.ConfiguredForPlatforms.Equal(state.ConfiguredForPlatforms)
}
