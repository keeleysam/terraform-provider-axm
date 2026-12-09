// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package mdm_server

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/identityschema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/setplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/neilmartin83/terraform-provider-axm/internal/client"
	"github.com/neilmartin83/terraform-provider-axm/internal/common"
)

var (
	_ resource.Resource                   = &MdmServerResource{}
	_ resource.ResourceWithConfigure      = &MdmServerResource{}
	_ resource.ResourceWithIdentity       = &MdmServerResource{}
	_ resource.ResourceWithImportState    = &MdmServerResource{}
	_ resource.ResourceWithModifyPlan     = &MdmServerResource{}
	_ resource.ResourceWithValidateConfig = &MdmServerResource{}
	_ resource.ResourceWithMoveState      = &MdmServerResource{}
)

const (
	defaultCreateTimeout = 10 * time.Minute
	defaultUpdateTimeout = 10 * time.Minute
	defaultDeleteTimeout = 10 * time.Minute
)

// rotationWarning is shown when a plan sends a new certificate to an existing server.
const rotationWarning = "Changing server_certificate_wo_version sends a new certificate, which immediately invalidates this server's current ADE token. Download a new token from Apple Business and upload it to your MDM afterwards."

var productFamilies = []string{
	string(client.MdmServerProductFamilyAppleTV),
	string(client.MdmServerProductFamilyIPad),
	string(client.MdmServerProductFamilyIPhone),
	string(client.MdmServerProductFamilyIPod),
	string(client.MdmServerProductFamilyMac),
	string(client.MdmServerProductFamilyVision),
	string(client.MdmServerProductFamilyWatch),
}

// NewMdmServerResource returns the axm_mdm_server resource.
func NewMdmServerResource() resource.Resource {
	return &MdmServerResource{}
}

// MdmServerResource manages an MDM server (the API's mdmServers object). It never touches device assignments.
type MdmServerResource struct {
	client *client.Client
}

func (r *MdmServerResource) Metadata(ctx context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_mdm_server"
}

func (r *MdmServerResource) Schema(ctx context.Context, req resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manages an MDM server (a device management service) in Apple Business Manager. Only the server itself is managed: device assignments belong to `axm_org_device_assigned_server`, and this resource never assigns or unassigns devices. Creating, updating and deleting servers requires the `business.api` scope.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "The MDM server's ID.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"server_name": schema.StringAttribute{
				Required:    true,
				Description: "The MDM server's name.",
			},
			"enable_mdm_disown_flag": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(true),
				Description: "Whether the MDM server may disown its devices, which most likely removes them from the organization permanently (the same outcome as the `axm_org_device_release` action). When omitted, Apple's default (`true`) applies and a different value in Apple Business shows as drift.",
			},
			"default_product_families": schema.SetAttribute{
				ElementType: types.StringType,
				Optional:    true,
				Computed:    true,
				Description: "Device types for which this is the default MDM server: any of `APPLE_TV`, `IPAD`, `IPHONE`, `IPOD`, `MAC`, `VISION`, `WATCH`. When not set, the server's defaults are left as they are and never sent. An empty set clears them. A device type can be the default on one server only: to move one, remove it from the other server first and apply, then add it here.",
				Validators: []validator.Set{
					setvalidator.ValueStringsAre(stringvalidator.OneOf(productFamilies...)),
				},
				PlanModifiers: []planmodifier.Set{setplanmodifier.UseStateForUnknown()},
			},
			"server_certificate_wo": schema.StringAttribute{
				Optional:    true,
				WriteOnly:   true,
				Description: "The MDM server's public key certificate, which Apple uses to encrypt the server token: PEM text (for example Fleet's `GET /api/v1/fleet/mdm/apple/ab_public_key`), or base64 of a PEM or DER file. Required when creating a server. Write-only: it is sent when the server is created and when `server_certificate_wo_version` changes from a value already recorded in state, never otherwise. Sending a certificate, even the same one, immediately invalidates the server's current ADE token.",
				Validators: []validator.String{
					stringvalidator.AlsoRequires(path.MatchRoot("server_certificate_name"), path.MatchRoot("server_certificate_wo_version")),
				},
			},
			"server_certificate_name": schema.StringAttribute{
				Optional:    true,
				Description: "The certificate's file name, sent to Apple with the certificate.",
				Validators: []validator.String{
					stringvalidator.AlsoRequires(path.MatchRoot("server_certificate_wo")),
				},
			},
			"server_certificate_wo_version": schema.Int64Attribute{
				Optional:    true,
				Description: "Change this to send the certificate in `server_certificate_wo` to Apple again, which rotates it and invalidates the server's current ADE token. The first value recorded after a create, import or move from `axm_device_management_service` sends nothing.",
				Validators: []validator.Int64{
					int64validator.AlsoRequires(path.MatchRoot("server_certificate_wo")),
				},
			},
			"server_certificate_sha256": schema.StringAttribute{
				Computed:    true,
				Description: "Lowercase hex SHA-256 fingerprint of the DER form of the certificate in `server_certificate_wo`, worked out at plan time when the server is created or `server_certificate_wo_version` changes, so the plan shows which certificate is recorded or sent.",
			},
			"server_type": schema.StringAttribute{
				Computed:      true,
				Description:   "The server type: `MDM`, `APPLE_CONFIGURATOR` or `APPLE_MDM`.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"status": schema.StringAttribute{
				Computed:    true,
				Description: "The server's status.",
			},
			"created_date_time": schema.StringAttribute{
				Computed:      true,
				Description:   "When the server was created. Apple returns MDM server timestamps about 8 hours off: Pacific time labeled `Z` (UTC).",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"updated_date_time": schema.StringAttribute{
				Computed:    true,
				Description: "When the server was last updated. Apple returns MDM server timestamps about 8 hours off: Pacific time labeled `Z` (UTC).",
			},
			"last_connected_date_time": schema.StringAttribute{
				Computed:    true,
				Description: "When the MDM server last connected to Apple.",
			},
			"last_connected_ip": schema.StringAttribute{
				Computed:    true,
				Description: "The IP address the MDM server last connected to Apple from.",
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

func (r *MdmServerResource) IdentitySchema(ctx context.Context, req resource.IdentitySchemaRequest, resp *resource.IdentitySchemaResponse) {
	resp.IdentitySchema = identityschema.Schema{
		Attributes: map[string]identityschema.Attribute{
			"id": identityschema.StringAttribute{
				Description:       "The MDM server's ID.",
				RequiredForImport: true,
			},
		},
	}
}

func (r *MdmServerResource) Configure(ctx context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	c, diags := common.ConfigureClient(req.ProviderData, "Resource")
	resp.Diagnostics.Append(diags...)
	if resp.Diagnostics.HasError() {
		return
	}
	r.client = c
}

func (r *MdmServerResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resource.ImportStatePassthroughWithIdentity(ctx, path.Root("id"), path.Root("id"), req, resp)
}

// ValidateConfig checks that a configured certificate is one, in any of the accepted forms.
func (r *MdmServerResource) ValidateConfig(ctx context.Context, req resource.ValidateConfigRequest, resp *resource.ValidateConfigResponse) {
	var cert types.String
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("server_certificate_wo"), &cert)...)
	if resp.Diagnostics.HasError() || cert.IsNull() || cert.IsUnknown() {
		return
	}
	if _, err := parseServerCertificate(cert.ValueString()); err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("server_certificate_wo"), "Invalid server certificate", err.Error())
	}
}

/*
ModifyPlan refuses server changes outside the business scope, requires a certificate at create, and works out server_certificate_sha256.

The fingerprint is taken from the configured certificate when the server is created or server_certificate_wo_version changes (including the first version recorded after an import or move, which sends nothing). Otherwise it keeps the value in state. Changing a version that state already holds is a rotation, which gets a warning because it invalidates the server's ADE token.
*/
func (r *MdmServerResource) ModifyPlan(ctx context.Context, req resource.ModifyPlanRequest, resp *resource.ModifyPlanResponse) {
	creating := req.State.Raw.IsNull()
	if req.Plan.Raw.IsNull() {
		if r.client != nil && !creating {
			common.RequireBusinessScope(r.client, &resp.Diagnostics, "Deleting an MDM server")
		}
		return
	}
	if r.client != nil && (creating || !req.Plan.Raw.Equal(req.State.Raw)) {
		action := "Updating an MDM server"
		if creating {
			action = "Creating an MDM server"
		}
		if !common.RequireBusinessScope(r.client, &resp.Diagnostics, action) {
			return
		}
	}

	var config, plan, state mdmServerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if !creating {
		resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	}
	if resp.Diagnostics.HasError() {
		return
	}

	var fingerprint types.String
	planned := plan.ServerCertificateWOVersion
	switch {
	case creating:
		if config.ServerCertificateWO.IsNull() {
			resp.Diagnostics.AddAttributeError(
				path.Root("server_certificate_wo"),
				"Missing server certificate",
				"server_certificate_wo is required when creating an MDM server, together with server_certificate_name and server_certificate_wo_version.",
			)
			return
		}
		fingerprint = certificateFingerprint(config.ServerCertificateWO)
	case planned.IsUnknown():
		fingerprint = types.StringUnknown()
	case planned.IsNull():
		fingerprint = types.StringNull()
	case planned.Equal(state.ServerCertificateWOVersion):
		fingerprint = state.ServerCertificateSHA256
	default:
		fingerprint = certificateFingerprint(config.ServerCertificateWO)
		if !state.ServerCertificateWOVersion.IsNull() {
			resp.Diagnostics.AddAttributeWarning(path.Root("server_certificate_wo_version"), "MDM server certificate will be replaced", rotationWarning)
		}
	}
	resp.Diagnostics.Append(resp.Plan.SetAttribute(ctx, path.Root("server_certificate_sha256"), fingerprint)...)
}

// serverCertificate is a certificate from server_certificate_wo in the form Apple takes: data is base64 of the file (PEM or DER), sha256 the fingerprint of the DER.
type serverCertificate struct {
	data   string
	sha256 string
}

/*
parseServerCertificate accepts PEM text, or base64 of a PEM or DER file, and checks that it holds an X.509 certificate.

PEM text is sent as base64 of the text exactly as given, and base64 input is sent as base64 of the decoded bytes, so PEM text and base64 of the same PEM file send identical data.
*/
func parseServerCertificate(input string) (serverCertificate, error) {
	var file []byte
	if strings.Contains(input, "-----BEGIN") {
		file = []byte(input)
	} else {
		compact := strings.Join(strings.Fields(input), "")
		decoded, err := base64.StdEncoding.DecodeString(compact)
		if err != nil {
			return serverCertificate{}, errors.New("server_certificate_wo must be PEM text (-----BEGIN CERTIFICATE-----) or base64 of a PEM or DER certificate file; it is neither")
		}
		file = decoded
	}

	der := file
	if strings.Contains(string(file), "-----BEGIN") {
		block, _ := pem.Decode(file)
		if block == nil || block.Type != "CERTIFICATE" {
			return serverCertificate{}, errors.New("server_certificate_wo must hold a PEM CERTIFICATE block (-----BEGIN CERTIFICATE-----)")
		}
		der = block.Bytes
	}
	if _, err := x509.ParseCertificate(der); err != nil {
		return serverCertificate{}, fmt.Errorf("server_certificate_wo is not a valid X.509 certificate: %w", err)
	}
	sum := sha256.Sum256(der)
	return serverCertificate{
		data:   base64.StdEncoding.EncodeToString(file),
		sha256: hex.EncodeToString(sum[:]),
	}, nil
}

// certificateFingerprint returns the SHA-256 fingerprint of a configured certificate, unknown when the certificate is unknown or invalid (ValidateConfig reports invalid ones).
func certificateFingerprint(cert types.String) types.String {
	if cert.IsNull() {
		return types.StringNull()
	}
	if cert.IsUnknown() {
		return types.StringUnknown()
	}
	parsed, err := parseServerCertificate(cert.ValueString())
	if err != nil {
		return types.StringUnknown()
	}
	return types.StringValue(parsed.sha256)
}
