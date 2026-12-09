// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package blueprint

import (
	"context"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/neilmartin83/terraform-provider-axm/internal/client"
	"github.com/neilmartin83/terraform-provider-axm/internal/common"
)

const (
	blueprintResourceType = "blueprints"
	defaultCreateTimeout  = 10 * time.Minute
	defaultUpdateTimeout  = 10 * time.Minute
	defaultDeleteTimeout  = 10 * time.Minute
)

var _ resource.Resource = &BlueprintResource{}
var _ resource.ResourceWithIdentity = &BlueprintResource{}
var _ resource.ResourceWithImportState = &BlueprintResource{}
var _ resource.ResourceWithModifyPlan = &BlueprintResource{}
var _ resource.ResourceWithUpgradeState = &BlueprintResource{}

var (
	pathOrgDeviceIDs = path.Root("org_device_ids")
	pathAppIDs       = path.Root("app_ids")
)

// relationshipDescription describes one relationship set attribute.
func relationshipDescription(what, relationship string) string {
	return what + " in the blueprint's " + relationship + " relationship. When set, this is the complete list: members not listed are removed. When omitted, Terraform never sends or compares this value, so changes made in Apple Business are kept. Apple silently drops IDs it does not recognize, so a wrong ID shows up as a difference on every plan rather than as an error."
}

// descriptionNotEmpty refuses an empty description. Apple stores no description as an empty string, so "" and an omitted description mean the same thing, and only the omitted form reads back consistently.
type descriptionNotEmpty struct{}

func (descriptionNotEmpty) Description(_ context.Context) string {
	return "string length must be at least 1; omit the attribute to clear the description"
}

func (v descriptionNotEmpty) MarkdownDescription(ctx context.Context) string {
	return v.Description(ctx)
}

func (descriptionNotEmpty) ValidateString(_ context.Context, req validator.StringRequest, resp *validator.StringResponse) {
	if req.ConfigValue.IsNull() || req.ConfigValue.IsUnknown() || req.ConfigValue.ValueString() != "" {
		return
	}
	resp.Diagnostics.AddAttributeError(req.Path, "Empty blueprint description", "description must not be an empty string. To clear a blueprint's description, omit the description attribute: Apple stores no description as an empty string, and an omitted description sends one.")
}

// NewBlueprintResource returns a new resource for managing Blueprints.
func NewBlueprintResource() resource.Resource {
	return &BlueprintResource{}
}

// BlueprintResource implements the Terraform resource for Blueprints.
type BlueprintResource struct {
	client *client.Client
}

func (r *BlueprintResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_blueprint"
}

func (r *BlueprintResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Version:     1,
		Description: "Manages a blueprint in Apple Business: apps, packages and Configurations that Apple Business applies to the devices, users and user groups in it. Requires `scope = \"business.api\"` (Apple Business only).\n\nEach relationship set (`app_ids`, `configuration_ids`, `package_ids`, `org_device_ids`, `user_ids`, `user_group_ids`) is managed only when it is written in config. A set in config is the complete member list for that relationship; a set left out of config is never sent, read or changed, so members attached in Apple Business stay attached. Apple creates a blueprint only with at least one member (`org_device_ids`, `user_ids` or `user_group_ids`) and at least one app, package or Configuration (`app_ids`, `package_ids` or `configuration_ids`), and both are checked at plan time. Apple requires them only at create: an update may remove the last member.\n\n`description` is managed like `name`: leaving it out of config means no description, so one set in Apple Business shows as a change and is cleared on apply.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "The blueprint's ID, assigned by Apple.",
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "The blueprint's name.",
			},
			"description": schema.StringAttribute{
				Optional:    true,
				Description: "The blueprint's description. When omitted, the blueprint has no description: a description set in Apple Business shows as a change in the plan and is cleared on apply. Apple stores no description as an empty string, so an empty string is not accepted; omit the attribute instead.",
				Validators:  []validator.String{descriptionNotEmpty{}},
			},
			"status": schema.StringAttribute{
				Computed:    true,
				Description: "The blueprint's status: `ACTIVE` or `TO_BE_DELETED`.",
			},
			"app_license_deficient": schema.BoolAttribute{
				Computed:    true,
				Description: "Whether the Blueprint is missing app licenses.",
			},
			"created_date_time": schema.StringAttribute{
				Computed:    true,
				Description: "When the blueprint was created.",
			},
			"updated_date_time": schema.StringAttribute{
				Computed:    true,
				Description: "When the blueprint was last updated.",
			},
			"app_ids": schema.SetAttribute{
				ElementType: types.StringType,
				Optional:    true,
				Description: relationshipDescription("App Store IDs of apps (such as `361309726`), as listed by the `axm_apps` data source,", "apps"),
			},
			"configuration_ids": schema.SetAttribute{
				ElementType: types.StringType,
				Optional:    true,
				Description: relationshipDescription("Configuration IDs, as listed by the `axm_configurations` data source or from `axm_configuration` resources,", "configurations"),
			},
			"package_ids": schema.SetAttribute{
				ElementType: types.StringType,
				Optional:    true,
				Description: relationshipDescription("Package IDs, as listed by the `axm_packages` data source,", "packages"),
			},
			"org_device_ids": schema.SetAttribute{
				ElementType: types.StringType,
				Optional:    true,
				Description: relationshipDescription("Device serial numbers (`orgDevices` IDs), as listed by the `axm_org_devices` data source,", "orgDevices") + " Warning: adding a device here makes Apple assign it to the organization's built-in device management server (\"Apple Business\", server type `APPLE_MDM`), moving it off any other MDM server. Removing it from this set, or deleting the blueprint, does not undo that assignment; use `axm_org_device_assigned_server` to move it back. Do not list a device here that also has an `axm_org_device_assigned_server` resource for another server: each would keep moving it back.",
			},
			"user_ids": schema.SetAttribute{
				ElementType: types.StringType,
				Optional:    true,
				Description: relationshipDescription("User IDs, as listed by the `axm_users` data source,", "users"),
			},
			"user_group_ids": schema.SetAttribute{
				ElementType: types.StringType,
				Optional:    true,
				Description: relationshipDescription("User group IDs, as listed by the `axm_user_groups` data source,", "userGroups"),
			},
			"timeouts": timeouts.Attributes(ctx, timeouts.Opts{
				Create:            true,
				Read:              true,
				Update:            true,
				Delete:            true,
				CreateDescription: "How long to wait for the create, including reading the members back, as a duration such as \"30s\" or \"2h45m\". Defaults to 10 minutes.",
				ReadDescription:   "How long to wait for a read, as a duration such as \"30s\" or \"2h45m\". Defaults to 10 minutes.",
				UpdateDescription: "How long to wait for an update, including reading the members back, as a duration such as \"30s\" or \"2h45m\". Defaults to 10 minutes.",
				DeleteDescription: "How long to wait for the delete, as a duration such as \"30s\" or \"2h45m\". Defaults to 10 minutes.",
			}),
		},
	}
}

func (r *BlueprintResource) IdentitySchema(ctx context.Context, req resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			"id": identityschema.StringAttribute{
				Description:       "The blueprint's ID, assigned by Apple.",
				RequiredForImport: true,
			},
		},
	}
}

func (r *BlueprintResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	c, diags := common.ConfigureClient(req.ProviderData, "Resource")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if c != nil && !common.RequireBusinessScope(c, &resp.Diagnostics, "axm_blueprint resource") {
		return
	}
	r.client = c
}

func (r *BlueprintResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("id"), path.Root("id"), req, resp)
}
