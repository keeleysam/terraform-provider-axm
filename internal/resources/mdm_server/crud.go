// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package mdm_server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflog"

	"github.com/neilmartin83/terraform-provider-axm/internal/client"
	"github.com/neilmartin83/terraform-provider-axm/internal/common"
)

// familyHolderPattern finds the holding server's ID in Apple's 409 detail, for example "FAILED_PRECONDITION: Product family AppleTV is already assigned to server CB2CB6EAFD5E42FC81F86F61C680E1DF".
var familyHolderPattern = regexp.MustCompile(`already assigned to server ([0-9A-Fa-f]+)`)

// familyNamePattern finds the family in the same detail. Apple spells it its own way (AppleTV for APPLE_TV), so it is matched loosely.
var familyNamePattern = regexp.MustCompile(`[Pp]roduct family (.+?) is already assigned`)

func withTimeout(ctx context.Context, get func(context.Context, time.Duration) (time.Duration, diag.Diagnostics), def time.Duration, diags *diag.Diagnostics) (context.Context, context.CancelFunc) {
	d, timeoutDiags := get(ctx, def)
	diags.Append(timeoutDiags...)
	return context.WithTimeout(ctx, d)
}

/*
Create creates the server with its certificate and enable_mdm_disown_flag (always sent, true when omitted), sets default_product_families with a second request when configured (Apple takes them only on update), and records what Apple then reports.

If that second request fails, the server exists and is kept: the failure is a warning rather than an error, so the server is not tainted and replaced. State records the configured families, as Terraform requires after a successful apply, and the next refresh reads Apple's, so the next plan shows default_product_families as an in-place update.
*/
func (r *MdmServerResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan, config mdmServerModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := withTimeout(ctx, plan.Timeouts.Create, defaultCreateTimeout, &resp.Diagnostics)
	defer cancel()
	if resp.Diagnostics.HasError() || !common.RequireBusinessScope(r.client, &resp.Diagnostics, "Creating an MDM server") {
		return
	}

	if config.ServerCertificateWO.IsNull() {
		resp.Diagnostics.AddError("Missing server certificate", "server_certificate_wo is required when creating an MDM server.")
		return
	}
	cert, err := parseServerCertificate(config.ServerCertificateWO.ValueString())
	if err != nil {
		resp.Diagnostics.AddError("Invalid server certificate", err.Error())
		return
	}

	created, err := r.client.CreateMdmServer(ctx, client.MdmServerCreateRequest{
		Data: client.MdmServerCreateRequestData{
			Type: "mdmServers",
			Attributes: client.MdmServerCreateAttributes{
				ServerName: plan.ServerName.ValueString(),
				ServerCertificate: client.MdmServerCertificate{
					Name: plan.ServerCertificateName.ValueString(),
					Data: cert.data,
				},
				EnableMdmDisownFlag: plan.EnableMdmDisownFlag.ValueBoolPointer(),
			},
		},
	})
	if err != nil {
		resp.Diagnostics.AddError("Failed to create MDM server", err.Error())
		return
	}
	tflog.Debug(ctx, "Created MDM server", map[string]any{"mdm_server_id": created.ID})

	var familiesErr error
	families := common.StringsFromSet[client.MdmServerProductFamily](config.DefaultProductFamilies)
	if len(families) > 0 {
		_, familiesErr = r.client.UpdateMdmServer(ctx, updateRequest(created.ID, client.MdmServerUpdateAttributes{DefaultProductFamilies: &families}))
	}

	state := plan
	if plan.ServerCertificateSHA256.IsUnknown() {
		state.ServerCertificateSHA256 = types.StringValue(cert.sha256)
	}
	r.finish(ctx, &state, created.ID, created, &resp.Diagnostics)
	if familiesErr != nil {
		state.DefaultProductFamilies = plan.DefaultProductFamilies
		r.addCreateFamiliesWarning(ctx, &resp.Diagnostics, familiesErr, families)
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(setIdentity(ctx, resp.Identity, created.ID)...)
}

func (r *MdmServerResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state mdmServerModel
	if req.State.Raw.IsNull() {
		var identity mdmServerIdentityModel
		if req.Identity == nil {
			resp.Diagnostics.AddError("Missing resource identity", "Terraform asked to read an MDM server without prior state or identity.")
			return
		}
		resp.Diagnostics.Append(req.Identity.Get(ctx, &identity)...)
		if resp.Diagnostics.HasError() {
			return
		}
		state = mdmServerModel{
			ID:                         identity.ID,
			ServerCertificateWO:        types.StringNull(),
			ServerCertificateName:      types.StringNull(),
			ServerCertificateWOVersion: types.Int64Null(),
			ServerCertificateSHA256:    types.StringNull(),
		}
	} else {
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
		if resp.Diagnostics.HasError() {
			return
		}
	}

	readCtx, cancel, diags := common.ResolveReadTimeout(ctx, state.Timeouts, common.DefaultReadTimeout)
	resp.Diagnostics.Append(diags...)
	defer cancel()
	if resp.Diagnostics.HasError() {
		return
	}

	srv, err := r.client.GetMdmServer(readCtx, state.ID.ValueString(), nil)
	if err != nil {
		if client.IsNotFound(err) {
			resp.State.RemoveResource(ctx)
			return
		}
		resp.Diagnostics.AddError("Failed to read MDM server", err.Error())
		return
	}
	resp.Diagnostics.Append(state.applyServer(srv)...)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
	resp.Diagnostics.Append(setIdentity(ctx, resp.Identity, srv.ID)...)
}

/*
Update sends one PATCH with only what changed: server_name, enable_mdm_disown_flag (which defaults to Apple's true when omitted), default_product_families (only when set in config), and the certificate only when server_certificate_wo_version changes from a value already in state. A version first recorded after an import or move is adopted without sending anything.
*/
func (r *MdmServerResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state, config mdmServerModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := withTimeout(ctx, plan.Timeouts.Update, defaultUpdateTimeout, &resp.Diagnostics)
	defer cancel()
	if resp.Diagnostics.HasError() || !common.RequireBusinessScope(r.client, &resp.Diagnostics, "Updating an MDM server") {
		return
	}

	id := state.ID.ValueString()
	var attrs client.MdmServerUpdateAttributes
	changed := false
	if !plan.ServerName.Equal(state.ServerName) {
		attrs.ServerName = plan.ServerName.ValueStringPointer()
		changed = true
	}
	if !plan.EnableMdmDisownFlag.Equal(state.EnableMdmDisownFlag) {
		attrs.EnableMdmDisownFlag = plan.EnableMdmDisownFlag.ValueBoolPointer()
		changed = true
	}
	var families []client.MdmServerProductFamily
	if !config.DefaultProductFamilies.IsNull() && !plan.DefaultProductFamilies.Equal(state.DefaultProductFamilies) {
		families = common.StringsFromSet[client.MdmServerProductFamily](plan.DefaultProductFamilies)
		if families == nil {
			families = []client.MdmServerProductFamily{}
		}
		attrs.DefaultProductFamilies = &families
		changed = true
	}

	rotate := !state.ServerCertificateWOVersion.IsNull() && !plan.ServerCertificateWOVersion.IsNull() && !plan.ServerCertificateWOVersion.Equal(state.ServerCertificateWOVersion)
	newState := plan
	needCert := rotate
	if plan.ServerCertificateSHA256.IsUnknown() {
		switch {
		case plan.ServerCertificateWOVersion.IsNull():
			newState.ServerCertificateSHA256 = types.StringNull()
		case plan.ServerCertificateWOVersion.Equal(state.ServerCertificateWOVersion):
			newState.ServerCertificateSHA256 = state.ServerCertificateSHA256
		default:
			needCert = true
		}
	}
	if needCert {
		if config.ServerCertificateWO.IsNull() {
			resp.Diagnostics.AddError("Missing server certificate", "server_certificate_wo must be set when server_certificate_wo_version changes.")
			return
		}
		cert, err := parseServerCertificate(config.ServerCertificateWO.ValueString())
		if err != nil {
			resp.Diagnostics.AddError("Invalid server certificate", err.Error())
			return
		}
		newState.ServerCertificateSHA256 = types.StringValue(cert.sha256)
		if rotate {
			attrs.ServerCertificate = &client.MdmServerCertificate{Name: plan.ServerCertificateName.ValueString(), Data: cert.data}
			changed = true
		}
	}

	var patched *client.MdmServer
	if changed {
		var err error
		patched, err = r.client.UpdateMdmServer(ctx, updateRequest(id, attrs))
		if err != nil {
			r.addUpdateError(ctx, &resp.Diagnostics, err, families)
			return
		}
		tflog.Debug(ctx, "Updated MDM server", map[string]any{"mdm_server_id": id, "certificate_sent": rotate})
	}

	if !r.finish(ctx, &newState, id, patched, &resp.Diagnostics) {
		resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &newState)...)
	resp.Diagnostics.Append(setIdentity(ctx, resp.Identity, id)...)
}

// Delete refuses while devices are assigned, clears the server's own default product families if it has any (Apple refuses to delete a default server), then deletes it. Nothing else is touched.
func (r *MdmServerResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state mdmServerModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	ctx, cancel := withTimeout(ctx, state.Timeouts.Delete, defaultDeleteTimeout, &resp.Diagnostics)
	defer cancel()
	if resp.Diagnostics.HasError() || !common.RequireBusinessScope(r.client, &resp.Diagnostics, "Deleting an MDM server") {
		return
	}
	id := state.ID.ValueString()

	devices, err := r.client.GetMdmServerDeviceIDs(ctx, id)
	if err != nil {
		if client.IsNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Failed to list the MDM server's devices", err.Error())
		return
	}
	if len(devices) > 0 {
		resp.Diagnostics.AddError(
			"MDM server has devices assigned",
			fmt.Sprintf("MDM server %q has %d devices assigned. Unassign them (for example by removing their axm_org_device_assigned_server resources) before destroying it.", state.ServerName.ValueString(), len(devices)),
		)
		return
	}

	srv, err := r.client.GetMdmServer(ctx, id, nil)
	if err != nil {
		if client.IsNotFound(err) {
			return
		}
		resp.Diagnostics.AddError("Failed to read MDM server", err.Error())
		return
	}
	if len(srv.Attributes.DefaultProductFamilies) > 0 {
		if _, err := r.client.ClearMdmServerDefaultFamilies(ctx, id); err != nil {
			resp.Diagnostics.AddError("Failed to clear the MDM server's default product families", err.Error())
			return
		}
	}

	if err := r.client.DeleteMdmServer(ctx, id); err != nil && !client.IsNotFound(err) {
		resp.Diagnostics.AddError("Failed to delete MDM server", err.Error())
	}
}

// finish reads the server back and copies every computed field into m. If the read fails it falls back to fallback (the create or update response) so what was applied is still recorded, and reports false when there is nothing to fall back to.
func (r *MdmServerResource) finish(ctx context.Context, m *mdmServerModel, id string, fallback *client.MdmServer, diags *diag.Diagnostics) bool {
	srv, err := r.client.GetMdmServer(ctx, id, nil)
	if err != nil {
		diags.AddError("Failed to read MDM server after applying changes", err.Error())
		if fallback == nil {
			return false
		}
		srv = fallback
	}
	diags.Append(m.applyServer(srv)...)
	return true
}

func updateRequest(id string, attrs client.MdmServerUpdateAttributes) client.MdmServerUpdateRequest {
	return client.MdmServerUpdateRequest{
		Data: client.MdmServerUpdateRequestData{Type: "mdmServers", ID: id, Attributes: attrs},
	}
}

func setIdentity(ctx context.Context, identity *tfsdk.ResourceIdentity, id string) diag.Diagnostics {
	if identity == nil {
		return nil
	}
	return identity.Set(ctx, mdmServerIdentityModel{ID: types.StringValue(id)})
}

// addUpdateError reports a failed PATCH. A 409 STATE_ERROR for a device type held by another server is explained in Terraform terms; anything else passes Apple's error through.
func (r *MdmServerResource) addUpdateError(ctx context.Context, diags *diag.Diagnostics, err error, requested []client.MdmServerProductFamily) {
	if msg, ok := r.familyConflict(ctx, err, requested); ok {
		diags.AddError("Default product family held by another MDM server", msg)
		return
	}
	diags.AddError("Failed to update MDM server", err.Error())
}

// addCreateFamiliesWarning reports a failed default_product_families PATCH after a successful create as a warning, explaining a 409 for a device type held by another server the same way addUpdateError does.
func (r *MdmServerResource) addCreateFamiliesWarning(ctx context.Context, diags *diag.Diagnostics, err error, requested []client.MdmServerProductFamily) {
	const created = " The MDM server was created and is kept; its default_product_families were not set, so the next plan shows them as an update."
	if msg, ok := r.familyConflict(ctx, err, requested); ok {
		diags.AddWarning("Default product family held by another MDM server", msg+created)
		return
	}
	diags.AddWarning("Failed to set the MDM server's default product families", err.Error()+"."+created)
}

/*
familyConflict turns Apple's 409 for a device type that is already another server's default into the provider's message, naming the device type and the holding server.

The holder's ID comes from Apple's detail and its name from a lookup (only the ID is shown if the lookup fails). The device type is the requested one the holder has, or else the one whose spelling matches Apple's; when neither is known, every requested device type is listed.
*/
func (r *MdmServerResource) familyConflict(ctx context.Context, err error, requested []client.MdmServerProductFamily) (string, bool) {
	var apiErr *client.APIError
	if len(requested) == 0 || !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusConflict || apiErr.Code != "STATE_ERROR" {
		return "", false
	}
	m := familyHolderPattern.FindStringSubmatch(apiErr.Detail)
	if m == nil {
		return "", false
	}
	holderID := m[1]
	holderLabel := holderID
	family := ""
	sorted := slices.Sorted(slices.Values(requested))
	if holder, err := r.client.GetMdmServer(ctx, holderID, nil); err == nil {
		holderLabel = fmt.Sprintf("%s (%s)", holder.Attributes.ServerName, holderID)
		for _, f := range sorted {
			if slices.Contains(holder.Attributes.DefaultProductFamilies, f) {
				family = string(f)
				break
			}
		}
	}
	if family == "" {
		if n := familyNamePattern.FindStringSubmatch(apiErr.Detail); n != nil {
			family = n[1]
			for _, f := range sorted {
				if looseFamily(string(f)) == looseFamily(n[1]) {
					family = string(f)
					break
				}
			}
		} else {
			family = orList(sorted)
		}
	}
	return fmt.Sprintf("Device type %s is already the default on MDM server %s. Remove it from that server's default_product_families first, then apply again.", family, holderLabel), true
}

// orList joins device types as "A", "A or B", "A, B or C".
func orList(families []client.MdmServerProductFamily) string {
	names := make([]string, len(families))
	for i, f := range families {
		names[i] = string(f)
	}
	if len(names) <= 1 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1]
}

// looseFamily lowercases s and drops everything but letters and digits, so APPLE_TV and AppleTV compare equal.
func looseFamily(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			return r
		case r >= 'A' && r <= 'Z':
			return r + ('a' - 'A')
		}
		return -1
	}, s)
}
