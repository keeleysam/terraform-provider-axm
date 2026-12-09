# Passwords are write-only: pass them from an ephemeral variable or ephemeral resource so they stay out of saved plan files. Store the password somewhere you can retrieve it before sending it; Terraform keeps no copy.
variable "recovery_lock_password" {
  type      = string
  ephemeral = true
}

variable "previous_recovery_lock_password" {
  type      = string
  ephemeral = true
  default   = null
}

action "axm_mdm_command_execution" "set_recovery_lock" {
  config {
    command_type     = "SET_RECOVERY_LOCK"
    serial_numbers   = ["C02ZM3DDMD6T"]
    new_password     = var.recovery_lock_password
    current_password = var.previous_recovery_lock_password
  }
}
