# SET_FIRMWARE_PASSWORD applies to Intel-based Macs. Like the recovery lock password, pass it from an ephemeral value and store it before sending it.
variable "firmware_password" {
  type      = string
  ephemeral = true
}

action "axm_mdm_command_execution" "set_firmware_password" {
  config {
    command_type   = "SET_FIRMWARE_PASSWORD"
    serial_numbers = ["C02VN4EEHV2J"]
    new_password   = var.firmware_password
  }
}
