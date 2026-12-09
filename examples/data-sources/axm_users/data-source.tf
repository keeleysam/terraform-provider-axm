data "axm_users" "all" {}

# Managed Apple Accounts mapped to user IDs, for example to fill user_ids on an axm_blueprint.
output "user_ids_by_account" {
  value = { for user in data.axm_users.all.users : user.managed_apple_account => user.id }
}

output "active_user_count" {
  value = length([for user in data.axm_users.all.users : user if user.status == "ACTIVE"])
}
