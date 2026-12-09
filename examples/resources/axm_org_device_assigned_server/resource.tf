variable "mdm_server_id" {
  description = "The MDM server to assign devices to, for example axm_mdm_server.fleet.id."
  type        = string
}

# Assign a device to the MDM server. Destroying the resource unassigns it, unless it has been moved to another server since.
resource "axm_org_device_assigned_server" "ipad" {
  serial_number = "DMPABCDE1234"
  mdm_server_id = var.mdm_server_id
}

# Migrate an enrolled device from the MDM server it is on now, forcing the migration at the deadline. Apple must report the device as isMdmMigrationCapable.
resource "axm_org_device_assigned_server" "mac" {
  serial_number          = "C02ABCDE5678"
  mdm_server_id          = var.mdm_server_id
  mdm_migration_deadline = "2027-03-01T17:00:00Z"
}
