data "axm_org_device_activation_lock_status" "example" {
  id = "GX7N12345XYZ"
}

# A device locked to a personal Apple Account has to be unlocked by its owner before it can be reused.
output "locked_to_personal_account" {
  value = data.axm_org_device_activation_lock_status.example.is_locked && data.axm_org_device_activation_lock_status.example.lock_type == "USER"
}
