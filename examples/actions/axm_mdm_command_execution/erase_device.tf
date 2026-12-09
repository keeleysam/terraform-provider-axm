# ERASE_DEVICE erases all content and settings and cannot be undone. List the devices explicitly and look each one up: axm_mdm_devices returns a device only if it is enrolled in Apple's built-in device management (the only devices commands reach), so a typo, a device on a third-party MDM server or one that has left the organization drops out instead of widening the command. If nothing matches, serial_numbers is empty and the action refuses to run.
locals {
  iphones_to_erase = ["F2LXK1AAHG7F", "F2LXK1BBHG7G"]
}

data "axm_mdm_devices" "iphones_to_erase" {
  for_each       = toset(local.iphones_to_erase)
  serial_number  = each.value
  product_family = "PRODUCT_FAMILY_IPHONE"
}

# Invoke only on demand, never from an action_trigger:
#   terraform plan  -invoke=action.axm_mdm_command_execution.erase_returned_iphones
#   terraform apply -invoke=action.axm_mdm_command_execution.erase_returned_iphones
action "axm_mdm_command_execution" "erase_returned_iphones" {
  config {
    command_type             = "ERASE_DEVICE"
    serial_numbers           = flatten([for lookup in data.axm_mdm_devices.iphones_to_erase : lookup.devices[*].serial_number])
    preserve_data_plan       = false
    disallow_proximity_setup = true
  }
}
