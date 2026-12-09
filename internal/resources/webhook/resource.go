// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package webhook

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
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/neilmartin83/terraform-provider-axm/internal/client"
	"github.com/neilmartin83/terraform-provider-axm/internal/common"
)

const (
	webhookResourceType  = "webhooks"
	defaultCreateTimeout = 10 * time.Minute
	defaultUpdateTimeout = 10 * time.Minute
	defaultDeleteTimeout = 10 * time.Minute
)

var _ resource.Resource = &WebhookResource{}
var _ resource.ResourceWithIdentity = &WebhookResource{}
var _ resource.ResourceWithImportState = &WebhookResource{}

// NewWebhookResource returns a new resource for managing webhooks.
func NewWebhookResource() resource.Resource {
	return &WebhookResource{}
}

// WebhookResource implements the Terraform resource for Apple Business webhooks.
type WebhookResource struct {
	client *client.Client
}

func (r *WebhookResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_webhook"
}

func (r *WebhookResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages a webhook that Apple Business calls with an HTTPS POST when a subscribed event happens. Each delivery carries an `x-apple-signature` header, `hmacsha256=<hex>`, the HMAC-SHA256 of the request body keyed with `secret_wo`; verify it in the receiver. Requires `scope = \"business.api\"` (Apple Business only).",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "The webhook's ID, assigned by Apple.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "The webhook's name.",
			},
			"enabled": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
				Description: "Whether the webhook is enabled. Defaults to true, Apple's default, so a webhook turned off in Apple Business while enabled is left out of config shows as a change back to true in the plan.",
			},
			"event_types": schema.SetAttribute{
				ElementType: types.StringType,
				Required:    true,
				Description: "The event types to subscribe to, in any order: `ORG_DEVICE_ATTRIBUTE_CHANGED` (an attribute of a device changes), `ORG_DEVICE_ATTRIBUTE_MIGRATION_DETAILS_CHANGED` (a device's MDM migration details change), `ORG_DEVICE_RELATIONSHIP_ASSIGNED_SERVER_CHANGED` (the MDM server a device is assigned to changes) or `ORG_DEVICE_RELATIONSHIP_WARRANTY_CHANGED` (a device's AppleCare coverage changes).",
				Validators: []validator.Set{
					setvalidator.SizeAtLeast(1),
					setvalidator.ValueStringsAre(stringvalidator.OneOf(
						"ORG_DEVICE_ATTRIBUTE_CHANGED",
						"ORG_DEVICE_ATTRIBUTE_MIGRATION_DETAILS_CHANGED",
						"ORG_DEVICE_RELATIONSHIP_ASSIGNED_SERVER_CHANGED",
						"ORG_DEVICE_RELATIONSHIP_WARRANTY_CHANGED",
					)),
				},
			},
			"secret_wo": schema.StringAttribute{
				Required:    true,
				Sensitive:   true,
				WriteOnly:   true,
				Description: "The shared secret Apple signs each delivery with, in the `x-apple-signature` header. Write-only: it is never stored in state, and Apple never returns it. It is sent at create and whenever `secret_wo_version` differs from the value in state.",
			},
			"secret_wo_version": schema.Int64Attribute{
				Required:    true,
				Description: "Change this value to send `secret_wo` to Apple again, for example when rotating the secret. Apple never returns the secret, so an imported webhook has no version in state and the first apply after the import sends `secret_wo`, replacing the secret Apple signs with. Re-sending a secret is harmless, unlike re-sending an `axm_mdm_server` certificate, so there is no adoption step here.",
			},
			"url": schema.StringAttribute{
				Required:    true,
				Description: "The HTTPS URL that receives webhook notifications.",
			},
			"created_date_time": schema.StringAttribute{
				Computed:      true,
				Description:   "When the webhook was created.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"updated_date_time": schema.StringAttribute{
				Computed:    true,
				Description: "When the webhook was last updated.",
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

func (r *WebhookResource) IdentitySchema(ctx context.Context, req resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			"id": identityschema.StringAttribute{
				Description:       "The webhook's ID, assigned by Apple.",
				RequiredForImport: true,
			},
		},
	}
}

func (r *WebhookResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	c, diags := common.ConfigureClient(req.ProviderData, "Resource")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if c != nil && !common.RequireBusinessScope(c, &resp.Diagnostics, "axm_webhook resource") {
		return
	}
	r.client = c
}

func (r *WebhookResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("id"), path.Root("id"), req, resp)
}
