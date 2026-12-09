// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

// Package webhook_redelivery implements the axm_webhook_redelivery action, which asks Apple to send an earlier webhook delivery's event again.
package webhook_redelivery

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

var _ action.ActionWithConfigure = &WebhookRedeliveryAction{}

// WebhookRedeliveryAction sends POST /v1/webhookDeliveries with the delivery to send again as the template relationship.
type WebhookRedeliveryAction struct {
	client *client.Client
}

// WebhookRedeliveryActionModel is the action's configuration.
type WebhookRedeliveryActionModel struct {
	DeliveryID types.String   `tfsdk:"delivery_id"`
	Timeouts   timeouts.Value `tfsdk:"timeouts"`
}

// NewWebhookRedeliveryAction returns the axm_webhook_redelivery action.
func NewWebhookRedeliveryAction() action.Action {
	return &WebhookRedeliveryAction{}
}

func (a *WebhookRedeliveryAction) Metadata(ctx context.Context, req action.MetadataRequest, resp *action.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_webhook_redelivery"
}

func (a *WebhookRedeliveryAction) Schema(ctx context.Context, req action.SchemaRequest, resp *action.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Asks Apple to send the event of an earlier webhook delivery again, for example after the endpoint was down. Apple records the attempt as a new delivery with `redelivery` set to true. Run it with `terraform apply -invoke=action.axm_webhook_redelivery.<name>` or from an `action_trigger`. The action fails when Apple reports the new delivery as FAILED, showing Apple's error message and the endpoint's HTTP status; a delivery Apple still reports as PENDING is not waited for, and its outcome shows up later in the `axm_webhook_deliveries` data source. Requires `scope = \"business.api\"`.",
		Attributes: map[string]schema.Attribute{
			"delivery_id": schema.StringAttribute{
				Required:    true,
				Description: "The ID of the delivery whose event is sent again (Apple's `template` relationship), as listed by the `axm_webhook_deliveries` data source.",
				Validators:  []validator.String{stringvalidator.LengthAtLeast(1)},
			},
			"timeouts": timeouts.AttributesWithOpts(ctx, timeouts.Opts{
				InvokeDescription: "How long to wait for Apple to accept the redelivery, including any rate limiting, as a duration such as \"2m\". Defaults to 5 minutes.",
			}),
		},
	}
}

func (a *WebhookRedeliveryAction) Configure(ctx context.Context, req action.ConfigureRequest, resp *action.ConfigureResponse) {
	c, diags := common.ConfigureClient(req.ProviderData, "Action")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if c != nil && !common.RequireBusinessScope(c, &resp.Diagnostics, "axm_webhook_redelivery action") {
		return
	}
	a.client = c
}

func (a *WebhookRedeliveryAction) Invoke(ctx context.Context, req action.InvokeRequest, resp *action.InvokeResponse) {
	var config WebhookRedeliveryActionModel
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

	deliveryID := config.DeliveryID.ValueString()
	d, err := a.client.CreateWebhookRedelivery(ctx, deliveryID)
	if err != nil {
		resp.Diagnostics.AddError("Webhook Redelivery Failed", fmt.Sprintf("Apple did not accept a redelivery of delivery %s: %s", deliveryID, err))
		return
	}

	attrs := d.Attributes
	switch attrs.DeliveryState {
	case "FAILED":
		resp.Diagnostics.AddError("Webhook Redelivery Failed", fmt.Sprintf("Apple sent delivery %s again as delivery %s, but it failed: %s (endpoint HTTP status %s).", deliveryID, d.ID, orUnknown(attrs.ErrorMessage), httpStatus(attrs.Response.HTTPStatusCode)))
	case "PENDING":
		resp.SendProgress(action.InvokeProgressEvent{Message: fmt.Sprintf("Apple accepted the redelivery of delivery %s as delivery %s, which is still pending; the axm_webhook_deliveries data source shows its outcome.", deliveryID, d.ID)})
	default:
		resp.SendProgress(action.InvokeProgressEvent{Message: fmt.Sprintf("Apple sent delivery %s again as delivery %s (%s, endpoint HTTP status %s).", deliveryID, d.ID, attrs.DeliveryState, httpStatus(attrs.Response.HTTPStatusCode))})
	}
}

func orUnknown(message string) string {
	if message == "" {
		return "Apple gave no error message"
	}
	return message
}

func httpStatus(code int) string {
	if code == 0 {
		return "unknown"
	}
	return fmt.Sprint(code)
}
