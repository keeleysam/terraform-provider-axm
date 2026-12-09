data "axm_mdm_device" "example" {
  id = "DEE58089D88646E78395FE80BEAAFF94"
}

output "example_device" {
  value = data.axm_mdm_device.example
}

# The apps installed on the device (Apple returns at most 100).
output "installed_bundle_ids" {
  value = [for app in data.axm_mdm_device.example.installed_apps : app.bundle_id]
}
