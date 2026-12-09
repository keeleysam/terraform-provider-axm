data "axm_organizational_units" "all" {}

# Organizational unit (location) names mapped to their API IDs. The API ID is a UUID, not the number in the unit's Apple Business web address. Names can be changed in Apple Business, so build this map once and keep the IDs in your configuration.
output "organizational_unit_ids_by_name" {
  value = { for unit in data.axm_organizational_units.all.organizational_units : unit.name => unit.id }
}
