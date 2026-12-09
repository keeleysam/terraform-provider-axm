// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package configuration

import (
	"context"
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

var _ resource.Resource = &ConfigurationResource{}
var _ resource.ResourceWithIdentity = &ConfigurationResource{}
var _ resource.ResourceWithImportState = &ConfigurationResource{}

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
		Description: "Manages a custom setting Configuration (a configuration profile) in Apple Business Manager.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "The Configuration ID.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "The Configuration name.",
			},
			"type": schema.StringAttribute{
				Computed:      true,
				Description:   "The Configuration type. The API only creates CUSTOM_SETTING configurations.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"configured_for_platforms": schema.SetAttribute{
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
				Description: "Platforms that the Configuration targets: PLATFORM_MACOS, PLATFORM_IOS, PLATFORM_TVOS or PLATFORM_VISIONOS. Set it to an empty list to clear the platforms; leaving it out keeps whatever Apple has.",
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
				Required:    true,
				CustomType:  plistType{},
				Description: "The configuration profile in Apple property list (.plist) XML format. Apple may return the profile reformatted; differences in whitespace, key order or header that leave the property list unchanged are not drift.",
			},
			"filename": schema.StringAttribute{
				Required:    true,
				Description: "The filename for the configuration profile (for example, Settings.mobileconfig).",
			},
			"created_date_time": schema.StringAttribute{
				Computed:      true,
				Description:   "The date and time the Configuration was created.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"updated_date_time": schema.StringAttribute{
				Computed:    true,
				Description: "The date and time the Configuration was last updated.",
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

func (r *ConfigurationResource) IdentitySchema(ctx context.Context, req resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			"id": identityschema.StringAttribute{
				Description:       "Configuration ID used to uniquely identify the Configuration.",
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
