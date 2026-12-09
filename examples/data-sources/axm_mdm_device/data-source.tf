data "axm_mdm_device" "example" {
  id = "DEE58089D88646E78395FE80BEAAFF94"
}

output "example_device" {
  value = data.axm_mdm_device.example
}
