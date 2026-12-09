// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package audit_events

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"net/url"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/datasource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/neilmartin83/terraform-provider-axm/internal/client"
	"github.com/neilmartin83/terraform-provider-axm/internal/common"
)

var _ datasource.DataSource = &AuditEventsDataSource{}

// NewAuditEventsDataSource returns a new data source for audit events.
func NewAuditEventsDataSource() datasource.DataSource {
	return &AuditEventsDataSource{}
}

// AuditEventsDataSource defines the data source implementation.
type AuditEventsDataSource struct {
	client *client.Client
}

// AuditEventsDataSourceModel describes the data source data model.
type AuditEventsDataSourceModel struct {
	ID             types.String      `tfsdk:"id"`
	Timeouts       timeouts.Value    `tfsdk:"timeouts"`
	StartTimestamp types.String      `tfsdk:"start_timestamp"`
	EndTimestamp   types.String      `tfsdk:"end_timestamp"`
	ActorID        types.String      `tfsdk:"actor_id"`
	SubjectID      types.String      `tfsdk:"subject_id"`
	EventType      types.String      `tfsdk:"event_type"`
	Limit          types.Int64       `tfsdk:"limit"`
	Fields         []types.String    `tfsdk:"fields"`
	Cursor         types.String      `tfsdk:"cursor"`
	Events         []AuditEventModel `tfsdk:"events"`
}

// AuditEventModel describes an audit event.
type AuditEventModel struct {
	ID                   types.String `tfsdk:"id"`
	Type                 types.String `tfsdk:"type"`
	EventDateTime        types.String `tfsdk:"event_date_time"`
	EventType            types.String `tfsdk:"event_type"`
	Category             types.String `tfsdk:"category"`
	ActorType            types.String `tfsdk:"actor_type"`
	ActorID              types.String `tfsdk:"actor_id"`
	ActorName            types.String `tfsdk:"actor_name"`
	SubjectType          types.String `tfsdk:"subject_type"`
	SubjectID            types.String `tfsdk:"subject_id"`
	SubjectName          types.String `tfsdk:"subject_name"`
	Outcome              types.String `tfsdk:"outcome"`
	GroupID              types.String `tfsdk:"group_id"`
	EventDataPropertyKey types.String `tfsdk:"event_data_property_key"`
	EventDataJSON        types.String `tfsdk:"event_data_json"`
}

func (d *AuditEventsDataSource) Metadata(ctx context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_audit_events"
}

func (d *AuditEventsDataSource) Schema(ctx context.Context, req datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Fetches the audit events in a time window, optionally narrowed to one actor, one subject or one event type. The data source reads every page Apple returns, so a busy window can be large. Apple does not record everything here: in testing there were no events for creating, changing or deleting MDM servers, for downloading MDM server tokens, or for creating or renaming organizational units, so the audit log cannot be used to alert on those. Event timestamps were checked to be true UTC. An API account whose role does not include audit events gets a 403 error. Requires `scope = \"business.api\"` (Apple Business only).",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Description: "A hash of the arguments, so the same arguments always give the same ID.",
				Computed:    true,
			},
			"timeouts": common.DataSourceTimeouts(ctx),
			"start_timestamp": schema.StringAttribute{
				Required:    true,
				Description: "The start of the time window, an ISO 8601 timestamp such as `2026-03-01T00:00:00Z`. Apple does not document whether the window includes its bounds.",
			},
			"end_timestamp": schema.StringAttribute{
				Required:    true,
				Description: "The end of the time window, an ISO 8601 timestamp such as `2026-03-02T00:00:00Z`. Apple does not document whether the window includes its bounds.",
			},
			"actor_id": schema.StringAttribute{
				Optional:    true,
				Description: "Only return events performed by the actor with this ID. Apple accepts one actor per query.",
			},
			"subject_id": schema.StringAttribute{
				Optional:    true,
				Description: "Only return events that affected the subject with this ID. Apple accepts one subject per query.",
			},
			"event_type": schema.StringAttribute{
				Optional:    true,
				Description: "Only return events of this type, one of Apple's [AuditEventType](https://developer.apple.com/documentation/applebusinessapi/auditeventtype) values such as `DEVICE_ASSIGNED_TO_SERVER`. Apple accepts one type per query.",
			},
			"limit": schema.Int64Attribute{
				Optional:    true,
				Description: "How many events to request per page, up to Apple's maximum of 1000, which is the default. The data source still reads every page, so this does not limit how many events are returned.",
			},
			"fields": schema.ListAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "The attributes to ask Apple for, sent as `fields[auditEvents]`. Use Apple's camelCase names, such as `eventDateTime` and `actorName`, not the attribute names of this data source. Attributes left out are null.",
			},
			"cursor": schema.StringAttribute{
				Optional:    true,
				Description: "A page cursor from Apple to start from instead of the first page. The data source then reads every page after it. Rarely needed.",
			},
			"events": schema.ListNestedAttribute{
				Computed:    true,
				Description: "The matching audit events, in the order Apple returns them.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id": schema.StringAttribute{
							Computed:    true,
							Description: "The audit event's ID, assigned by Apple.",
						},
						"type": schema.StringAttribute{
							Computed:    true,
							Description: "The resource type. Always `auditEvents`.",
						},
						"event_date_time": schema.StringAttribute{
							Computed:    true,
							Description: "When the event happened, an ISO 8601 timestamp in UTC.",
						},
						"event_type": schema.StringAttribute{
							Computed:    true,
							Description: "The event type, one of Apple's [AuditEventType](https://developer.apple.com/documentation/applebusinessapi/auditeventtype) values.",
						},
						"category": schema.StringAttribute{
							Computed:    true,
							Description: "The event's category: `ORGANIZATION`, `ACCOUNT_ACTIVITY`, `DEVICE_INVENTORY`, `PURCHASING`, `DEVICE_MANAGEMENT`, `WEBHOOK_ACTIVITY` or `ACCESS_MANAGEMENT`.",
						},
						"actor_type": schema.StringAttribute{
							Computed:    true,
							Description: "What performed the action: `USER`, `API_USER` (an API account) or `SYSTEM`.",
						},
						"actor_id": schema.StringAttribute{
							Computed:    true,
							Description: "Unique identifier of the actor.",
						},
						"actor_name": schema.StringAttribute{
							Computed:    true,
							Description: "Display name of the actor.",
						},
						"subject_type": schema.StringAttribute{
							Computed:    true,
							Description: "What the action affected: `ORGANIZATION`, `USER`, `LOCATION`, `DEVICE`, `COLLECTION`, `DEVICE_MANAGEMENT_SETTING`, `SUBSCRIPTION`, `DOMAIN`, `API_USER`, `WEBHOOK`, `ROLE`, `IDP` or `INVITATION`.",
						},
						"subject_id": schema.StringAttribute{
							Computed:    true,
							Description: "Unique identifier of the subject.",
						},
						"subject_name": schema.StringAttribute{
							Computed:    true,
							Description: "Display name of the subject.",
						},
						"outcome": schema.StringAttribute{
							Computed:    true,
							Description: "The result of the action: `SUCCESS` or `FAILURE`.",
						},
						"group_id": schema.StringAttribute{
							Computed:    true,
							Description: "Identifier for grouping related events.",
						},
						"event_data_property_key": schema.StringAttribute{
							Computed:    true,
							Description: "The name of the attribute in which Apple returns this event's details, such as `eventDataApiAccountCreatedWithKey`. The details themselves are in `event_data_json`.",
						},
						"event_data_json": schema.StringAttribute{
							Computed:    true,
							Description: "The event's details as a JSON object: every attribute Apple returned besides the ones above, keyed by Apple's attribute name, so the details are under the key named by `event_data_property_key`, for example `{\"eventDataApiAccountCreatedWithKey\":{...}}`.",
						},
					},
				},
			},
		},
	}
}

func (d *AuditEventsDataSource) Configure(ctx context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	c, diags := common.ConfigureClient(req.ProviderData, "Data Source")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	if c != nil && !common.RequireBusinessScope(c, &resp.Diagnostics, "axm_audit_events data source") {
		return
	}
	d.client = c
}

func (d *AuditEventsDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var data AuditEventsDataSourceModel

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

	queryParams := url.Values{}
	queryParams.Set("filter[startTimestamp]", data.StartTimestamp.ValueString())
	queryParams.Set("filter[endTimestamp]", data.EndTimestamp.ValueString())

	if !data.ActorID.IsNull() && !data.ActorID.IsUnknown() && data.ActorID.ValueString() != "" {
		queryParams.Set("filter[actorId]", data.ActorID.ValueString())
	}
	if !data.SubjectID.IsNull() && !data.SubjectID.IsUnknown() && data.SubjectID.ValueString() != "" {
		queryParams.Set("filter[subjectId]", data.SubjectID.ValueString())
	}
	if !data.EventType.IsNull() && !data.EventType.IsUnknown() && data.EventType.ValueString() != "" {
		queryParams.Set("filter[type]", data.EventType.ValueString())
	}
	if !data.Limit.IsNull() && !data.Limit.IsUnknown() && data.Limit.ValueInt64() > 0 {
		queryParams.Set("limit", strconv.FormatInt(data.Limit.ValueInt64(), 10))
	}
	if len(data.Fields) > 0 {
		fieldValues := make([]string, 0, len(data.Fields))
		for _, field := range data.Fields {
			if !field.IsNull() && !field.IsUnknown() && field.ValueString() != "" {
				fieldValues = append(fieldValues, field.ValueString())
			}
		}
		if len(fieldValues) > 0 {
			queryParams.Set("fields[auditEvents]", strings.Join(fieldValues, ","))
		}
	}
	if !data.Cursor.IsNull() && !data.Cursor.IsUnknown() && data.Cursor.ValueString() != "" {
		queryParams.Set("cursor", data.Cursor.ValueString())
	}

	events, err := d.client.GetAuditEvents(readCtx, queryParams)
	if err != nil {
		resp.Diagnostics.AddError("Unable to read audit events", err.Error())
		return
	}

	data.Events = make([]AuditEventModel, 0, len(events))
	for _, event := range events {
		data.Events = append(data.Events, flattenAuditEvent(event))
	}

	data.ID = types.StringValue(common.DataSourceID("axm_audit_events", queryParams))

	tflog.Debug(ctx, "Read audit events", map[string]any{
		"event_count": len(data.Events),
	})

	resp.Diagnostics.Append(resp.State.Set(ctx, &data)...)
}

func flattenAuditEvent(event client.AuditEvent) AuditEventModel {
	additional, _ := json.Marshal(event.Attributes.Additional, json.Deterministic(true), json.FormatNilMapAsNull(true), jsontext.EscapeForHTML(true))

	return AuditEventModel{
		ID:                   types.StringValue(event.ID),
		Type:                 types.StringValue(event.Type),
		EventDateTime:        types.StringPointerValue(common.StringPointerOrNil(event.Attributes.EventDateTime)),
		EventType:            types.StringPointerValue(common.StringPointerOrNil(event.Attributes.Type)),
		Category:             types.StringPointerValue(common.StringPointerOrNil(event.Attributes.Category)),
		ActorType:            types.StringPointerValue(common.StringPointerOrNil(event.Attributes.ActorType)),
		ActorID:              types.StringPointerValue(common.StringPointerOrNil(event.Attributes.ActorID)),
		ActorName:            types.StringPointerValue(common.StringPointerOrNil(event.Attributes.ActorName)),
		SubjectType:          types.StringPointerValue(common.StringPointerOrNil(event.Attributes.SubjectType)),
		SubjectID:            types.StringPointerValue(common.StringPointerOrNil(event.Attributes.SubjectID)),
		SubjectName:          types.StringPointerValue(common.StringPointerOrNil(event.Attributes.SubjectName)),
		Outcome:              types.StringPointerValue(common.StringPointerOrNil(event.Attributes.Outcome)),
		GroupID:              types.StringPointerValue(common.StringPointerOrNil(event.Attributes.GroupID)),
		EventDataPropertyKey: types.StringPointerValue(common.StringPointerOrNil(event.Attributes.EventDataPropertyKey)),
		EventDataJSON:        types.StringValue(string(additional)),
	}
}
