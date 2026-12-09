# The unit's API ID (a UUID), as found with axm_organizational_units.
data "axm_organizational_unit" "head_office" {
  id = "4d5f1647-8026-4a4e-aaa4-6d40be6c543b"
}

output "head_office_user_count" {
  value = length(data.axm_organizational_unit.head_office.user_ids)
}
