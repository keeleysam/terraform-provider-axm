# Releasing a device removes it from the organization permanently. List the devices explicitly: filtering axm_org_devices by serial_number can only narrow this list, so a typo or a device that has already left the organization drops out instead of widening the release. Filtering on status as well keeps a device that is still assigned to a device management service out of it. If nothing matches, serial_numbers is empty and the action refuses to run.
locals {
  retired_serial_numbers = ["F2LXK1AAHG7F", "F2LXK1BBHG7G"]
}

data "axm_org_devices" "retired" {
  serial_number = local.retired_serial_numbers
  status        = ["UNASSIGNED"]
}

# Invoke only on demand, never from an action_trigger:
#   terraform plan  -invoke=action.axm_org_device_release.retired
#   terraform apply -invoke=action.axm_org_device_release.retired
action "axm_org_device_release" "retired" {
  config {
    serial_numbers = [for d in data.axm_org_devices.retired.devices : d.serial_number]
  }
}
