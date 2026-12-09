# CLEAR_PASSCODE removes the passcode from a supervised iPhone or iPad, leaving it open to whoever holds it. Target one device at a time, by serial number.
action "axm_mdm_command_execution" "clear_passcode" {
  config {
    command_type   = "CLEAR_PASSCODE"
    serial_numbers = ["DMPXK2CCJF8H"]
  }
}
