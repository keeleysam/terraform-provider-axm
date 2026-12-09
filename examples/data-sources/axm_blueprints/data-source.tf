data "axm_blueprints" "all" {}

# Blueprint names mapped to IDs.
output "blueprint_ids_by_name" {
  value = { for blueprint in data.axm_blueprints.all.blueprints : blueprint.name => blueprint.id }
}

# Blueprints that do not have enough app licenses for their members.
output "short_of_licenses" {
  value = [for blueprint in data.axm_blueprints.all.blueprints : blueprint.name if blueprint.app_license_deficient]
}
