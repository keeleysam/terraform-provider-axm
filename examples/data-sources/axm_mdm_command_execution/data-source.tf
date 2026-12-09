data "axm_mdm_command_execution" "example" {
  id = "A3C7E49F18DB4B2FA6D8E91C53720BDE"
}

output "command_status_summary" {
  value = data.axm_mdm_command_execution.example.status_summary
}

output "devices_that_reported_an_error" {
  value = [
    for device in data.axm_mdm_command_execution.example.per_device_status : device.serial_number
    if device.status == "Error"
  ]
}
