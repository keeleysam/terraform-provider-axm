// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package mdm_server

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// legacyTypeName is the 1.x resource that axm_mdm_server replaces.
const legacyTypeName = "axm_device_management_service"

/*
legacySchema is the schema of axm_device_management_service as the 1.x providers wrote it (the last 1.x version, a superset of the earlier ones), used only to read 1.x state in MoveState.

State written by older 1.x versions lacks some of these attributes; they decode as null. Attributes the schema doesn't know are ignored.
*/
func legacySchema(ctx context.Context) *schema.Schema {
	return &schema.Schema{
		Attributes: map[string]schema.Attribute{
			"id":                       schema.StringAttribute{Computed: true},
			"name":                     schema.StringAttribute{Required: true},
			"type":                     schema.StringAttribute{Computed: true},
			"status":                   schema.StringAttribute{Computed: true},
			"device_count":             schema.Int64Attribute{Computed: true},
			"default_product_families": schema.ListAttribute{ElementType: types.StringType, Computed: true},
			"last_connected_date_time": schema.StringAttribute{Computed: true},
			"last_connected_ip":        schema.StringAttribute{Computed: true},
			"created_date_time":        schema.StringAttribute{Computed: true},
			"updated_date_time":        schema.StringAttribute{Computed: true},
			"allow_release":            schema.BoolAttribute{Optional: true, Computed: true},
			"server_certificate": schema.SingleNestedAttribute{
				Optional: true,
				Attributes: map[string]schema.Attribute{
					"name": schema.StringAttribute{Required: true},
					"data": schema.StringAttribute{Required: true, Sensitive: true},
				},
			},
			"timeouts": timeouts.Attributes(ctx, timeouts.Opts{
				Create: true,
				Read:   true,
				Update: true,
				Delete: true,
			}),
			"device_ids": schema.SetAttribute{ElementType: types.StringType, Optional: true, Computed: true},
			"migrated_devices": schema.SetNestedAttribute{
				Optional: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":                 schema.StringAttribute{Required: true},
						"migration_deadline": schema.StringAttribute{Required: true},
					},
				},
			},
		},
	}
}

type legacyCertificateModel struct {
	Name types.String `tfsdk:"name"`
	Data types.String `tfsdk:"data"`
}

type legacyMigrationModel struct {
	ID                types.String `tfsdk:"id"`
	MigrationDeadline types.String `tfsdk:"migration_deadline"`
}

type legacyModel struct {
	ID                     types.String            `tfsdk:"id"`
	Name                   types.String            `tfsdk:"name"`
	Type                   types.String            `tfsdk:"type"`
	Status                 types.String            `tfsdk:"status"`
	DeviceCount            types.Int64             `tfsdk:"device_count"`
	DefaultProductFamilies types.List              `tfsdk:"default_product_families"`
	LastConnectedDateTime  types.String            `tfsdk:"last_connected_date_time"`
	LastConnectedIP        types.String            `tfsdk:"last_connected_ip"`
	CreatedDateTime        types.String            `tfsdk:"created_date_time"`
	UpdatedDateTime        types.String            `tfsdk:"updated_date_time"`
	AllowRelease           types.Bool              `tfsdk:"allow_release"`
	ServerCertificate      *legacyCertificateModel `tfsdk:"server_certificate"`
	Timeouts               timeouts.Value          `tfsdk:"timeouts"`
	DeviceIDs              types.Set               `tfsdk:"device_ids"`
	MigratedDevices        []legacyMigrationModel  `tfsdk:"migrated_devices"`
}

/*
MoveState carries axm_device_management_service state over to axm_mdm_server for a moved block, without calling Apple.

name becomes server_name, allow_release enable_mdm_disown_flag and server_certificate.name server_certificate_name. The certificate data, device_ids, migrated_devices and device_count are dropped. server_certificate_wo_version stays null, so the first version in config is recorded as adopted and no certificate is sent.
*/
func (r *MdmServerResource) MoveState(ctx context.Context) []resource.StateMover {
	return []resource.StateMover{
		{
			SourceSchema: legacySchema(ctx),
			StateMover: func(ctx context.Context, req resource.MoveStateRequest, resp *resource.MoveStateResponse) {
				if req.SourceTypeName != legacyTypeName {
					return
				}
				if req.SourceSchemaVersion != 0 || req.SourceState == nil {
					resp.Diagnostics.AddError(
						"Unable to move axm_device_management_service state",
						"The prior state could not be read with the 1.x axm_device_management_service schema. Remove the moved block and import the server into axm_mdm_server by its ID instead.",
					)
					return
				}

				var old legacyModel
				resp.Diagnostics.Append(req.SourceState.Get(ctx, &old)...)
				if resp.Diagnostics.HasError() {
					return
				}

				families := types.SetNull(types.StringType)
				if !old.DefaultProductFamilies.IsNull() && !old.DefaultProductFamilies.IsUnknown() {
					set, diags := types.SetValue(types.StringType, old.DefaultProductFamilies.Elements())
					resp.Diagnostics.Append(diags...)
					families = set
				}
				certName := types.StringNull()
				if old.ServerCertificate != nil {
					certName = old.ServerCertificate.Name
				}

				moved := mdmServerModel{
					ID:                         old.ID,
					ServerName:                 old.Name,
					EnableMdmDisownFlag:        old.AllowRelease,
					DefaultProductFamilies:     families,
					ServerCertificateWO:        types.StringNull(),
					ServerCertificateName:      certName,
					ServerCertificateWOVersion: types.Int64Null(),
					ServerCertificateSHA256:    types.StringNull(),
					ServerType:                 old.Type,
					Status:                     old.Status,
					CreatedDateTime:            old.CreatedDateTime,
					UpdatedDateTime:            old.UpdatedDateTime,
					LastConnectedDateTime:      old.LastConnectedDateTime,
					LastConnectedIP:            old.LastConnectedIP,
					Timeouts:                   ensureTimeouts(old.Timeouts),
				}
				resp.Diagnostics.Append(resp.TargetState.Set(ctx, &moved)...)
				if resp.TargetIdentity != nil {
					resp.Diagnostics.Append(setIdentity(ctx, resp.TargetIdentity, old.ID.ValueString())...)
				}
			},
		},
	}
}
