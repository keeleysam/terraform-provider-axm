# Look up a user's ID by Managed Apple Account, then read the user.
data "axm_users" "all" {}

data "axm_user" "example" {
  id = one([for user in data.axm_users.all.users : user.id if user.managed_apple_account == "jane.appleseed@example.com"])
}

output "example_user_roles" {
  value = [for role in data.axm_user.example.role_ou_list : "${role.role_name} in ${role.ou_id}"]
}
