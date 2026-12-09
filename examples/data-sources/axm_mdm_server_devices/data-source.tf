data "axm_mdm_server_devices" "example" {
  mdm_server_id = "3983DD69413741B2AD47D42E60169DC0"
}

output "device_serial_numbers" {
  value = data.axm_mdm_server_devices.example.serial_numbers
}
