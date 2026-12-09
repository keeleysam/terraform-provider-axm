variable "mdm_server_id" {
  description = "The MDM server to assign devices to, for example axm_mdm_server.fleet.id."
  type        = string
}

variable "migration_deadline" {
  description = "When the Mac must have migrated, as an RFC 3339 timestamp at most 90 days ahead, for example 2027-01-15T17:00:00Z. A date in the past makes the Mac migrate immediately, without letting the user postpone it."
  type        = string
}

# Assign a device to the MDM server. Destroying the resource unassigns it, unless it has been moved to another server since.
resource "axm_org_device_assigned_server" "ipad" {
  serial_number = "DMPABCDE1234"
  mdm_server_id = var.mdm_server_id
}

# Migrate an enrolled Mac from the MDM server it is on now, forcing the migration at the deadline. Apple must report the device as isMdmMigrationCapable.
resource "axm_org_device_assigned_server" "mac" {
  serial_number          = "C02ABCDE5678"
  mdm_server_id          = var.mdm_server_id
  mdm_migration_deadline = var.migration_deadline
}
