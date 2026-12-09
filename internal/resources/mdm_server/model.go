// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package mdm_server

import (
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/neilmartin83/terraform-provider-axm/internal/client"
	"github.com/neilmartin83/terraform-provider-axm/internal/common"
)

// mdmServerModel is the Terraform state of an axm_mdm_server.
type mdmServerModel struct {
	ID                         types.String   `tfsdk:"id"`
	ServerName                 types.String   `tfsdk:"server_name"`
	EnableMdmDisownFlag        types.Bool     `tfsdk:"enable_mdm_disown_flag"`
	DefaultProductFamilies     types.Set      `tfsdk:"default_product_families"`
	ServerCertificateWO        types.String   `tfsdk:"server_certificate_wo"`
	ServerCertificateName      types.String   `tfsdk:"server_certificate_name"`
	ServerCertificateWOVersion types.Int64    `tfsdk:"server_certificate_wo_version"`
	ServerCertificateSHA256    types.String   `tfsdk:"server_certificate_sha256"`
	ServerType                 types.String   `tfsdk:"server_type"`
	Status                     types.String   `tfsdk:"status"`
	CreatedDateTime            types.String   `tfsdk:"created_date_time"`
	UpdatedDateTime            types.String   `tfsdk:"updated_date_time"`
	LastConnectedDateTime      types.String   `tfsdk:"last_connected_date_time"`
	LastConnectedIP            types.String   `tfsdk:"last_connected_ip"`
	Timeouts                   timeouts.Value `tfsdk:"timeouts"`
}

// mdmServerIdentityModel is the resource identity shared by the resource and its list resource.
type mdmServerIdentityModel struct {
	ID types.String `tfsdk:"id"`
}

// mdmServerListModel holds the list resource's filters.
type mdmServerListModel struct {
	ServerName         types.String `tfsdk:"server_name"`
	ServerNameContains types.String `tfsdk:"server_name_contains"`
	ServerType         types.String `tfsdk:"server_type"`
}

var timeoutAttributeTypes = map[string]attr.Type{
	"create": types.StringType,
	"read":   types.StringType,
	"update": types.StringType,
	"delete": types.StringType,
}

// ensureTimeouts gives a null timeouts value the object type Terraform expects, so it can be written to state.
func ensureTimeouts(value timeouts.Value) timeouts.Value {
	if value.IsNull() && !value.IsUnknown() {
		value.Object = types.ObjectNull(timeoutAttributeTypes)
	}
	return value
}

/*
applyServer copies everything Apple returns for a server into m. default_product_families is always a known set, empty when Apple reports null, so a config of [] and a server with no defaults agree.

The certificate attributes are not touched: Apple never returns the certificate, so they keep whatever the plan or prior state recorded.
*/
func (m *mdmServerModel) applyServer(srv *client.MdmServer) diag.Diagnostics {
	m.ID = types.StringValue(srv.ID)
	m.ServerName = types.StringValue(srv.Attributes.ServerName)
	m.EnableMdmDisownFlag = types.BoolPointerValue(srv.Attributes.EnableMdmDisownFlag)
	families := srv.Attributes.DefaultProductFamilies
	if families == nil {
		families = []client.MdmServerProductFamily{}
	}
	set, diags := common.StringsToSet(families)
	m.DefaultProductFamilies = set
	m.ServerType = types.StringValue(srv.Attributes.ServerType)
	m.Status = common.StringPointerToTypesString(srv.Attributes.Status)
	m.CreatedDateTime = types.StringValue(srv.Attributes.CreatedDateTime)
	m.UpdatedDateTime = types.StringValue(srv.Attributes.UpdatedDateTime)
	m.LastConnectedDateTime = types.StringPointerValue(srv.Attributes.LastConnectedDateTime)
	m.LastConnectedIP = types.StringPointerValue(srv.Attributes.LastConnectedIp)
	m.ServerCertificateWO = types.StringNull()
	m.Timeouts = ensureTimeouts(m.Timeouts)
	return diags
}

// newListedModel builds the full resource state for a server found by the list resource. Nothing about its certificate is known.
func newListedModel(srv *client.MdmServer) (mdmServerModel, diag.Diagnostics) {
	m := mdmServerModel{
		ServerCertificateWO:        types.StringNull(),
		ServerCertificateName:      types.StringNull(),
		ServerCertificateWOVersion: types.Int64Null(),
		ServerCertificateSHA256:    types.StringNull(),
		Timeouts:                   ensureTimeouts(timeouts.Value{}),
	}
	diags := m.applyServer(srv)
	return m, diags
}
