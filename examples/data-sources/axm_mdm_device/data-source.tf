# Look up the device's ID by serial number, then read its details.
data "axm_mdm_devices" "by_serial" {
  serial_number = "C02X1234ABCD"
}

data "axm_mdm_device" "example" {
  id = one(data.axm_mdm_devices.by_serial.devices).id
}

output "example_device" {
  value = {
    os_version            = data.axm_mdm_device.example.os_version
    is_file_vault_enabled = data.axm_mdm_device.example.is_file_vault_enabled
    last_check_in         = data.axm_mdm_device.example.last_check_in_date_time
  }
}

# The apps installed on the device (Apple returns at most 100).
output "installed_bundle_ids" {
  value = [for app in data.axm_mdm_device.example.installed_apps : app.bundle_id]
}
