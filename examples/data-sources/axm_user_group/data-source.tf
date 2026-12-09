# Look up a user group's ID by name, then read its members.
data "axm_user_groups" "all" {}

data "axm_user_group" "engineering" {
  id = one([for group in data.axm_user_groups.all.groups : group.id if group.name == "Engineering"])
}

output "engineering_member_ids" {
  value = data.axm_user_group.engineering.user_ids
}
