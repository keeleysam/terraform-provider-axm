// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

// Package webhook_ping implements the axm_webhook_ping action, which asks Apple to send a ping event to a webhook.
package webhook_ping

import (
	"context"
	"fmt"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/action/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/action"
	"github.com/hashicorp/terraform-plugin-framework/action/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/neilmartin83/terraform-provider-axm/internal/client"
	"github.com/neilmartin83/terraform-provider-axm/internal/common"
)

// defaultInvokeTimeout bounds the request, including waiting out Apple's rate limiting.
const defaultInvokeTimeout = 5 * time.Minute

var _ action.ActionWithConfigure = &WebhookPingAction{}

// WebhookPingAction sends POST /v1/webhookPings.
type WebhookPingAction struct {
	client *client.Client
}

// WebhookPingActionModel is the action's configuration.
type WebhookPingActionModel struct {
	WebhookID types.String   `tfsdk:"webhook_id"`
	Timeouts  timeouts.Value `tfsdk:"timeouts"`
}

// NewWebhookPingAction returns the axm_webhook_ping action.
func NewWebhookPingAction() action.Action {
	return &WebhookPingAction{}
}

func (a *WebhookPingAction) Metadata(ctx context.Context, req action.MetadataRequest, resp *action.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_webhook_ping"
}

func (a *WebhookPingAction) Schema(ctx context.Context, req action.SchemaRequest, resp *action.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Asks Apple to send a ping event to a webhook's URL, to check that the endpoint receives Apple's events. Run it with `terraform apply -invoke=action.axm_webhook_ping.<name>` or from an `action_trigger`. The action only checks that Apple accepted the ping: it does not wait for or check the delivery, so an unreachable endpoint still succeeds. Apple records the ping as a delivery whose event has `is_ping_event` set; check its `delivery_state` (`SUCCEEDED`, `FAILED` or `PENDING`) with the `axm_webhook_deliveries` data source. Requires `scope = \"business.api\"`.",
		Attributes: map[string]schema.Attribute{
			"webhook_id": schema.StringAttribute{
				Required:    true,
				Description: "The ID of the webhook to ping.",
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"timeouts": timeouts.AttributesWithOpts(ctx, timeouts.Opts{
				InvokeDescription: "How long to wait for Apple to accept the ping, including any rate limiting, as a duration such as \"2m\". Defaults to 5 minutes.",
			}),
		},
	}
}

func (a *WebhookPingAction) Configure(ctx context.Context, req action.ConfigureRequest, resp *action.ConfigureResponse) {
	c, diags := common.ConfigureClient(req.ProviderData, "Action")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if c != nil && !common.RequireBusinessScope(c, &resp.Diagnostics, "axm_webhook_ping action") {
		return
	}
	a.client = c
}

func (a *WebhookPingAction) Invoke(ctx context.Context, req action.InvokeRequest, resp *action.InvokeResponse) {
	var config WebhookPingActionModel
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

	webhookID := config.WebhookID.ValueString()
	pingID, err := a.client.CreateWebhookPing(ctx, webhookID)
	if err != nil {
		resp.Diagnostics.AddError("Webhook Ping Failed", fmt.Sprintf("Apple did not accept a ping for webhook %s: %s", webhookID, err))
		return
	}
	resp.SendProgress(action.InvokeProgressEvent{Message: fmt.Sprintf("Apple accepted ping %s for webhook %s.", pingID, webhookID)})
}
