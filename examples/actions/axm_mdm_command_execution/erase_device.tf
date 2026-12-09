# ERASE_DEVICE erases all content and settings and cannot be undone. List the devices explicitly: filtering axm_org_devices by serial_number can only narrow this list, so a typo or a device that has left the organization drops out instead of widening the command. If nothing matches, serial_numbers is empty and the action refuses to run.
locals {
  iphones_to_erase = ["F2LXK1AAHG7F", "F2LXK1BBHG7G"]
}

data "axm_org_devices" "iphones_to_erase" {
  serial_number  = local.iphones_to_erase
  product_family = ["iPhone"]
}

# Invoke only on demand, never from an action_trigger:
#   terraform plan  -invoke=action.axm_mdm_command_execution.erase_returned_iphones
#   terraform apply -invoke=action.axm_mdm_command_execution.erase_returned_iphones
action "axm_mdm_command_execution" "erase_returned_iphones" {
  config {
    command_type             = "ERASE_DEVICE"
    serial_numbers           = [for d in data.axm_org_devices.iphones_to_erase.devices : d.serial_number]
    preserve_data_plan       = false
    disallow_proximity_setup = true
  }
}
