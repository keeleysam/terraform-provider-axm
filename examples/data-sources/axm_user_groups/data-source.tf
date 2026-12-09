data "axm_user_groups" "all" {}

output "user_group_ids_by_name" {
  value = { for group in data.axm_user_groups.all.groups : group.name => group.id }
}
