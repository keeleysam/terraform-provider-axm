// Copyright Neil Martin 2026
// SPDX-License-Identifier: MPL-2.0

package device_management_service

import (
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// MdmDeviceMigrationModel describes a device being migrated to this MDM server
// and the deadline by which its migration must complete.
type MdmDeviceMigrationModel struct {
	ID                types.String `tfsdk:"id"`
	MigrationDeadline types.String `tfsdk:"migration_deadline"`
}
