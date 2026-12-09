// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package org_device_assigned_server

import (
	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// assignedServerModel is the Terraform state of an axm_org_device_assigned_server.
type assignedServerModel struct {
	ID                   types.String   `tfsdk:"id"`
	SerialNumber         types.String   `tfsdk:"serial_number"`
	MdmServerID          types.String   `tfsdk:"mdm_server_id"`
	MdmMigrationDeadline types.String   `tfsdk:"mdm_migration_deadline"`
	MdmMigrationStatus   types.String   `tfsdk:"mdm_migration_status"`
	Timeouts             timeouts.Value `tfsdk:"timeouts"`
}

// assignedServerIdentityModel is the resource identity: the device's serial number.
type assignedServerIdentityModel struct {
	SerialNumber types.String `tfsdk:"serial_number"`
}

// deviceFacts is what Apple reports about a device at one moment: the server it is assigned to ("" when unassigned) and its MDM migration attributes.
type deviceFacts struct {
	serverID string
	capable  bool
	status   string
	deadline string
}

// migrating reports whether Apple has an MDM migration in progress for the device.
func (f deviceFacts) migrating() bool {
	return f.status == "REQUESTED" || f.status == "STARTED"
}

/*
applyFacts records what Apple reports in m. mdm_server_id and mdm_migration_status always follow Apple.

mdm_migration_deadline is compared with Apple's only while a migration is in progress: then a different instant is drift and Apple's value is recorded. Otherwise, in particular once the migration has reached SUCCESS, the configured value is kept and never compared, so there is no drift and no late update.
*/
func (m *assignedServerModel) applyFacts(f deviceFacts) {
	m.ID = m.SerialNumber
	m.MdmServerID = types.StringValue(f.serverID)
	m.MdmMigrationStatus = types.StringNull()
	if f.status != "" {
		m.MdmMigrationStatus = types.StringValue(f.status)
	}
	if f.migrating() && f.deadline != "" && !sameInstant(f.deadline, m.MdmMigrationDeadline) {
		m.MdmMigrationDeadline = types.StringValue(f.deadline)
	}
	m.Timeouts = ensureTimeouts(m.Timeouts)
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
