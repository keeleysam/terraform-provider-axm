// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package webhook_deliveries

import (
	"context"
	"net/url"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/neilmartin83/terraform-provider-axm/internal/client"
	"github.com/neilmartin83/terraform-provider-axm/internal/common"
)

var _ datasource.DataSource = &WebhookDeliveriesDataSource{}

// NewWebhookDeliveriesDataSource returns a data source for a webhook's delivery history.
func NewWebhookDeliveriesDataSource() datasource.DataSource {
	return &WebhookDeliveriesDataSource{}
}

// WebhookDeliveriesDataSource fetches delivery history for one webhook.
type WebhookDeliveriesDataSource struct {
	client *client.Client
}

// WebhookDeliveriesDataSourceModel describes the delivery history data source.
type WebhookDeliveriesDataSourceModel struct {
	ID                       types.String               `tfsdk:"id"`
	WebhookID                types.String               `tfsdk:"webhook_id"`
	DeliveryState            types.String               `tfsdk:"delivery_state"`
	CreatedDateTimeAtOrAfter types.String               `tfsdk:"created_date_time_at_or_after"`
	CreatedDateTimeAtBefore  types.String               `tfsdk:"created_date_time_at_before"`
	IncludeEvent             types.Bool                 `tfsdk:"include_event"`
	Timeouts                 timeouts.Value             `tfsdk:"timeouts"`
	Deliveries               []WebhookDeliveryDataModel `tfsdk:"deliveries"`
}

// WebhookDeliveryDataModel describes one delivery.
type WebhookDeliveryDataModel struct {
	ID                 types.String           `tfsdk:"id"`
	CreatedDateTime    types.String           `tfsdk:"created_date_time"`
	DeliveryState      types.String           `tfsdk:"delivery_state"`
	ErrorMessage       types.String           `tfsdk:"error_message"`
	Redelivery         types.Bool             `tfsdk:"redelivery"`
	SentDateTime       types.String           `tfsdk:"sent_date_time"`
	RequestURL         types.String           `tfsdk:"request_url"`
	ResponseHTTPStatus types.Int64            `tfsdk:"response_http_status_code"`
	ResponseBody       types.String           `tfsdk:"response_body"`
	EventID            types.String           `tfsdk:"event_id"`
	Event              *WebhookEventDataModel `tfsdk:"event"`
}

// WebhookEventDataModel describes the event a delivery sent. It is only set when include_event is true.
type WebhookEventDataModel struct {
	ID              types.String `tfsdk:"id"`
	EventType       types.String `tfsdk:"event_type"`
	Payload         types.String `tfsdk:"payload"`
	IsPingEvent     types.Bool   `tfsdk:"is_ping_event"`
	CreatedDateTime types.String `tfsdk:"created_date_time"`
}

// deliveryStates are the values Apple documents for a delivery's state.
var deliveryStates = []string{"SUCCEEDED", "FAILED", "PENDING"}

func (d *WebhookDeliveriesDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_webhook_deliveries"
}

func (d *WebhookDeliveriesDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Fetches the delivery history of a webhook in Apple Business: the state, times, request URL and endpoint response of each delivery, and optionally the event it sent. Use it to find failed deliveries to resend with the `axm_webhook_redelivery` action. Requires `scope = \"business.api\"` (Apple Business only).",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:    true,
				Description: "A hash of `webhook_id` and the filter values, so the same arguments always give the same ID.",
			},
			"webhook_id": schema.StringAttribute{
				Required:    true,
				Description: "The ID of the webhook whose deliveries are fetched.",
			},
			"delivery_state": common.StringFilterAttribute("Only return deliveries in this state: `SUCCEEDED`, `FAILED` or `PENDING`. Apple documents one value for this filter, so to fetch two states use two data sources.", deliveryStates),
			"created_date_time_at_or_after": schema.StringAttribute{
				Optional:    true,
				Description: "Only return deliveries created at or after this RFC 3339 date and time, such as 2026-11-01T00:00:00Z.",
				Validators:  []validator.String{common.RFC3339Validator()},
			},
			"created_date_time_at_before": schema.StringAttribute{
				Optional:    true,
				Description: "Only return deliveries created before this RFC 3339 date and time, such as 2026-12-01T00:00:00Z.",
				Validators:  []validator.String{common.RFC3339Validator()},
			},
			"include_event": schema.BoolAttribute{
				Optional:    true,
				Description: "Whether to ask Apple for the event each delivery sent, which fills in the event attribute of every delivery. Defaults to false, which leaves event null.",
			},
			"timeouts": timeouts.Attributes(ctx),
			"deliveries": schema.ListNestedAttribute{
				Computed:    true,
				Description: "The webhook's deliveries.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							Computed:    true,
							Description: "The delivery ID.",
						},
						"created_date_time": schema.StringAttribute{
							Computed:    true,
							Description: "The date and time the delivery was created.",
						},
						"delivery_state": schema.StringAttribute{
							Computed:    true,
							Description: "The delivery state: `SUCCEEDED`, `FAILED` or `PENDING`.",
						},
						"error_message": schema.StringAttribute{
							Computed:    true,
							Description: "The error message, if delivery failed.",
						},
						"redelivery": schema.BoolAttribute{
							Computed:    true,
							Description: "Whether this delivery is a redelivery.",
						},
						"sent_date_time": schema.StringAttribute{
							Computed:    true,
							Description: "The date and time the delivery was sent.",
						},
						"request_url": schema.StringAttribute{
							Computed:    true,
							Description: "The webhook URL to which the delivery was sent.",
						},
						"response_http_status_code": schema.Int64Attribute{
							Computed:    true,
							Description: "The HTTP status code returned by the webhook endpoint.",
						},
						"response_body": schema.StringAttribute{
							Computed:    true,
							Description: "The response body returned by the webhook endpoint. It is whatever your endpoint sent back and is stored in state.",
						},
						"event_id": schema.StringAttribute{
							Computed:    true,
							Description: "The ID of the event associated with the delivery.",
						},
						"event": schema.SingleNestedAttribute{
							Computed:    true,
							Description: "The event the delivery sent. Null unless include_event is true.",
							Attributes: map[string]schema.Attribute{
								"id": schema.StringAttribute{
									Computed:    true,
									Description: "The event ID.",
								},
								"event_type": schema.StringAttribute{
									Computed:    true,
									Description: "The event type: `ORG_DEVICE_ATTRIBUTE_CHANGED`, `ORG_DEVICE_ATTRIBUTE_MIGRATION_DETAILS_CHANGED`, `ORG_DEVICE_RELATIONSHIP_ASSIGNED_SERVER_CHANGED` or `ORG_DEVICE_RELATIONSHIP_WARRANTY_CHANGED`.",
								},
								"payload": schema.StringAttribute{
									Computed:    true,
									Description: "The payload of the event, a JSON document in a string. It carries device details such as serial numbers and is stored in state. Apple describes each event's payload in [Understanding Apple Business API webhook events](https://developer.apple.com/documentation/apple-school-and-business-manager-api/understanding-apple-business-api-webhook-events).",
								},
								"is_ping_event": schema.BoolAttribute{
									Computed:    true,
									Description: "Whether the event is a ping event.",
								},
								"created_date_time": schema.StringAttribute{
									Computed:    true,
									Description: "The date and time the event was created.",
								},
							},
						},
					},
				},
			},
		},
	}
}

func (d *WebhookDeliveriesDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	c, diags := common.ConfigureClient(req.ProviderData, "Data Source")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if c != nil && !common.RequireBusinessScope(c, &resp.Diagnostics, "axm_webhook_deliveries data source") {
		return
	}
	d.client = c
}

func (d *WebhookDeliveriesDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data WebhookDeliveriesDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &data)...)
	if resp.Diagnostics.HasError() {
		return
	}

	readCtx, cancel, timeoutDiags := common.ResolveReadTimeout(ctx, data.Timeouts, common.DefaultReadTimeout)
	resp.Diagnostics.Append(timeoutDiags...)
	if resp.Diagnostics.HasError() {
		return
	}
	defer cancel()

	params := url.Values{}
	if v, ok := common.NormalizedFilterString(data.DeliveryState); ok {
		params.Set("filter[deliveryState]", v)
	}
	if v, ok := common.NormalizedFilterString(data.CreatedDateTimeAtOrAfter); ok {
		params.Set("filter[createdDateTimeAtOrAfter]", v)
	}
	if v, ok := common.NormalizedFilterString(data.CreatedDateTimeAtBefore); ok {
		params.Set("filter[createdDateTimeAtBefore]", v)
	}
	if data.IncludeEvent.ValueBool() {
		params.Set("include", "event")
	}

	deliveries, err := d.client.GetWebhookDeliveries(readCtx, data.WebhookID.ValueString(), params)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read Webhook Deliveries", err.Error())
		return
	}

	data.Deliveries = make([]WebhookDeliveryDataModel, 0, len(deliveries))
	for _, delivery := range deliveries {
		model := WebhookDeliveryDataModel{
			ID:                 types.StringValue(delivery.ID),
			CreatedDateTime:    types.StringValue(delivery.Attributes.CreatedDateTime),
			DeliveryState:      types.StringValue(delivery.Attributes.DeliveryState),
			ErrorMessage:       types.StringValue(delivery.Attributes.ErrorMessage),
			Redelivery:         types.BoolValue(delivery.Attributes.Redelivery),
			SentDateTime:       types.StringValue(delivery.Attributes.SentDateTime),
			RequestURL:         types.StringValue(delivery.Attributes.Request.URL),
			ResponseHTTPStatus: types.Int64Value(int64(delivery.Attributes.Response.HTTPStatusCode)),
			ResponseBody:       types.StringValue(delivery.Attributes.Response.Body),
			EventID:            types.StringValue(delivery.Relationships.Event.Data.ID),
		}
		if delivery.Event != nil {
			model.Event = &WebhookEventDataModel{
				ID:              types.StringValue(delivery.Event.ID),
				EventType:       types.StringValue(delivery.Event.Attributes.EventType),
				Payload:         types.StringValue(delivery.Event.Attributes.Payload),
				IsPingEvent:     types.BoolValue(delivery.Event.Attributes.IsPingEvent),
				CreatedDateTime: types.StringValue(delivery.Event.Attributes.CreatedDateTime),
			}
		}
		data.Deliveries = append(data.Deliveries, model)
	}
	params.Set("webhook_id", data.WebhookID.ValueString())
	data.ID = types.StringValue(common.DataSourceID("axm_webhook_deliveries", params))

	tflog.Debug(ctx, "Read webhook deliveries", map[string]any{
		"webhook_id":     data.WebhookID.ValueString(),
		"delivery_count": len(data.Deliveries),
	})
	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}
