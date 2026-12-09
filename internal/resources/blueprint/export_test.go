// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package blueprint

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"

	"github.com/neilmartin83/terraform-provider-axm/internal/client"
	"github.com/neilmartin83/terraform-provider-axm/internal/common"
)

/*
NewBlueprintResourceV0 returns axm_blueprint as 1.x stored it: schema version 0, the six sets Optional and Computed, and devices in device_ids. It supports import, read and delete only, and Read fills every set the way 1.x did, so a test can import with it to get genuine 1.x state and then switch to the real provider to exercise the state upgrader.
*/
func NewBlueprintResourceV0() resource.Resource {
	return &blueprintResourceV0{}
}

type blueprintResourceV0 struct {
	client *client.Client
}

func (r *blueprintResourceV0) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_blueprint"
}

func (r *blueprintResourceV0) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = *blueprintSchemaV0(ctx)
}

func (r *blueprintResourceV0) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	c, diags := common.ConfigureClient(req.ProviderData, "Resource")
	resp.Diagnostics.Append(diags...)
	r.client = c
}

func (r *blueprintResourceV0) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughID(ctx, path.Root("id"), req, resp)
}

func (r *blueprintResourceV0) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var old blueprintModelV0
	resp.Diagnostics.Append(req.State.Get(ctx, &old)...)
	if resp.Diagnostics.HasError() {
		return
	}
	current := &BlueprintResource{client: r.client}
	var m BlueprintModel
	if err := current.refreshBlueprintAttributes(ctx, old.ID.ValueString(), &m); err != nil {
		resp.Diagnostics.AddError("read", err.Error())
		return
	}
	if err := current.populateRelationshipSets(ctx, old.ID.ValueString(), &m, false); err != nil {
		resp.Diagnostics.AddError("read relationships", err.Error())
		return
	}
	state := blueprintModelV0{
		ID: m.ID, Name: m.Name, Description: m.Description, Status: m.Status,
		AppLicenseDeficient: m.AppLicenseDeficient, CreatedDateTime: m.CreatedDateTime, UpdatedDateTime: m.UpdatedDateTime,
		AppIDs: m.AppIDs, ConfigurationIDs: m.ConfigurationIDs, PackageIDs: m.PackageIDs, DeviceIDs: m.OrgDeviceIDs,
		UserIDs: m.UserIDs, UserGroupIDs: m.UserGroupIDs, Timeouts: ensureBlueprintTimeouts(old.Timeouts),
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *blueprintResourceV0) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	resp.Diagnostics.AddError("not supported", "the 1.x test shim only imports")
}

func (r *blueprintResourceV0) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	resp.Diagnostics.AddError("not supported", "the 1.x test shim only imports")
}

func (r *blueprintResourceV0) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var old blueprintModelV0
	resp.Diagnostics.Append(req.State.Get(ctx, &old)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteBlueprint(ctx, old.ID.ValueString()); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("delete", err.Error())
	}
}
