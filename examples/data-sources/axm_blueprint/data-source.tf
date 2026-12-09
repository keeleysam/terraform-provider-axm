# Look up a blueprint's ID by name, then read its apps and members.
data "axm_blueprints" "all" {}

data "axm_blueprint" "engineering" {
  id = one([for blueprint in data.axm_blueprints.all.blueprints : blueprint.id if blueprint.name == "Engineering"])
}

output "engineering_blueprint" {
  value = {
    app_ids        = data.axm_blueprint.engineering.app_ids
    user_group_ids = data.axm_blueprint.engineering.user_group_ids
    device_count   = length(data.axm_blueprint.engineering.org_device_ids)
  }
}
