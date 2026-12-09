# Lost Mode for one missing iPhone. These commands change nothing on the device that can't be reversed. Run them on demand, reviewing the serial numbers first:
#   terraform plan  -invoke=action.axm_mdm_command_execution.lost_mode_on
#   terraform apply -invoke=action.axm_mdm_command_execution.lost_mode_on

# The data source returns the device only if it is enrolled in Apple's built-in device management, the only devices commands reach. If it is not, serial_numbers is empty and the action refuses to run.
data "axm_mdm_devices" "missing_iphone" {
  serial_number = "DNQG1234ABCD"
}

action "axm_mdm_command_execution" "lost_mode_on" {
  config {
    command_type   = "ENABLE_LOST_MODE"
    serial_numbers = [for d in data.axm_mdm_devices.missing_iphone.devices : d.serial_number]
    message        = "This iPhone belongs to Example Corp. Please call us."
    phone_number   = "1-800-555-0199"
    footnote       = "Reward offered"
  }
}

action "axm_mdm_command_execution" "play_sound" {
  config {
    command_type   = "PLAY_LOST_MODE_SOUND"
    serial_numbers = [for d in data.axm_mdm_devices.missing_iphone.devices : d.serial_number]
  }
}

# While a device is in Lost Mode it rejects every other command (error 12078), so take it out of Lost Mode before sending anything else.
action "axm_mdm_command_execution" "lost_mode_off" {
  config {
    command_type   = "DISABLE_LOST_MODE"
    serial_numbers = [for d in data.axm_mdm_devices.missing_iphone.devices : d.serial_number]
  }
}

# Lock every Mac in a list with a message. The list can come from any expression; at most 100 serial numbers per command. A locked Mac needs a PIN to unlock, which this API neither takes nor returns (Apple Business presumably generates it), so know how you will unlock it before sending.
action "axm_mdm_command_execution" "lock_macs" {
  config {
    command_type   = "DEVICE_LOCK"
    serial_numbers = ["C02XK0AAJGH5", "C02YL1BBJGH6"]
    message        = "This Mac has been locked by IT."
    phone_number   = "1-800-555-0199"
  }
}

# Rotate the FileVault recovery key of every supervised Mac with FileVault on macOS 15 or later. Apple takes at most 100 serial numbers per command, and the action refuses a longer list.
data "axm_mdm_devices" "filevault_macs" {
  platform              = "PLATFORM_MACOS"
  is_supervised         = true
  is_file_vault_enabled = true

  os_version_range = {
    gte = "15.0"
  }
}

action "axm_mdm_command_execution" "rotate_file_vault_keys" {
  config {
    command_type   = "ROTATE_FILE_VAULT_KEY"
    serial_numbers = [for d in data.axm_mdm_devices.filevault_macs.devices : d.serial_number]
  }
}
