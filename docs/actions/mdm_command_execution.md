---
page_title: "axm_mdm_command_execution Action - terraform-provider-axm"
subcategory: ""
description: |-
  Sends a device management command (Apple Business API 2.9, POST /v1/mdmCommandExecutions) to up to 100 devices and waits until every device has answered. Commands reach only devices enrolled in Apple Business's built-in device management; Apple rejects any other serial number, including devices managed by a third-party MDM server. Apple accepts or rejects each device separately: devices it accepts are sent the command even when others are rejected, and the action then fails and names the rejected ones. The action also fails when a device reports an error (the message names the serial number and the device's error chain), or when a device has not answered by the timeout. The command always goes to the device channel (DEVICE), the only channel Apple documents. Run it with terraform apply -invoke=action.axm_mdm_command_execution.<name> or from an action_trigger. Requires scope = "business.api".
  ERASE_DEVICE, CLEAR_PASSCODE, SET_RECOVERY_LOCK and SET_FIRMWARE_PASSWORD cannot be undone or can lock people out of devices, and there is no confirmation step: the action sends whatever serial numbers its configuration produces. Read the warnings on this page before using them.
---

# axm_mdm_command_execution (Action)

Sends a device management command (Apple Business API 2.9, `POST /v1/mdmCommandExecutions`) to up to 100 devices and waits until every device has answered. Commands reach only devices enrolled in Apple Business's built-in device management; Apple rejects any other serial number, including devices managed by a third-party MDM server. Apple accepts or rejects each device separately: devices it accepts are sent the command even when others are rejected, and the action then fails and names the rejected ones. The action also fails when a device reports an error (the message names the serial number and the device's error chain), or when a device has not answered by the timeout. The command always goes to the device channel (`DEVICE`), the only channel Apple documents. Run it with `terraform apply -invoke=action.axm_mdm_command_execution.<name>` or from an `action_trigger`. Requires `scope = "business.api"`.

`ERASE_DEVICE`, `CLEAR_PASSCODE`, `SET_RECOVERY_LOCK` and `SET_FIRMWARE_PASSWORD` cannot be undone or can lock people out of devices, and there is no confirmation step: the action sends whatever serial numbers its configuration produces. Read the warnings on this page before using them.

## Before sending a command

- **Only devices on Apple's built-in device management.** Apple sends these commands only to devices enrolled in Apple Business's built-in device management, and rejects serial numbers of other devices, including devices managed by a third-party MDM server. The `axm_mdm_devices` data source returns only devices the command can reach.
- **A rejected serial number does not stop the others.** Apple accepts or rejects each device separately. Devices Apple accepts are sent the command even when others are rejected; the action then fails and names the rejected ones. Treat a failed run of a destructive command as having happened on every device it does not name.
- **No confirmation step.** The action sends the command to whatever serial numbers its configuration produces, whether they are typed in or come from a data source or any other expression. Check the list before sending: `terraform plan -invoke=action.axm_mdm_command_execution.<name>` shows the command type and every serial number (passwords show as `(write-only attribute)`), and `terraform apply -invoke=...` shows the same and asks for approval unless you pass `-auto-approve`.
- **`action_trigger` fires during ordinary applies.** An `action_trigger` in a resource's `lifecycle` block runs the action in a normal `terraform apply` whenever its events happen (`after_create`, `after_update` and so on), including when the resource is replaced or someone's unrelated change touches it. Attached to a destructive command type, that is an erase or a lock-out during a routine apply. Invoke destructive command types only with `-invoke`.
- **Commands stay queued.** A device that is offline runs the command when it next checks in. If the timeout passes first the action fails, but Apple keeps the command queued, and this API offers no way to cancel it. Look up the outcome later with the `axm_mdm_command_execution` data source.
- **Pass passwords as ephemeral values.** `new_password`, `current_password` and `password` are write-only: actions keep no state, and the provider redacts them from its logs. Given an ephemeral value (an ephemeral variable or an ephemeral resource), they also never appear in plans. A literal value or an ordinary variable is written into a saved plan file (`terraform plan -out`).

## Example Usage

```terraform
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
```

### Unlocking after `DEVICE_LOCK`

~> **Note:** A Mac locked with `DEVICE_LOCK` needs a PIN to unlock. The API takes no PIN, and neither the command nor the `axm_mdm_command_execution` data source returns one, so Apple Business presumably generates it (an inference, not verified). Where Apple Business would show the PIN has not been checked, so find out how you will unlock the Mac before locking it. Apple refuses `DEVICE_LOCK` while a lock is pending or when the device is already locked.

## Destructive command types

`ERASE_DEVICE`, `CLEAR_PASSCODE`, `SET_RECOVERY_LOCK` and `SET_FIRMWARE_PASSWORD` cannot be undone or can lock people out of devices. For each of them:

- List the serial numbers explicitly. When they come from a data source, look each one up with `axm_mdm_devices` filtered by `serial_number` (and, for extra safety, by `product_family`), so the result can only be a subset of your list and holds only devices the command can reach; never feed a destructive command from a broad filter such as a product family or an OS version alone.
- Keep the action out of `action_trigger` and invoke it on demand.
- Review the serial numbers with `terraform plan -invoke` and run `terraform apply -invoke` without `-auto-approve`.

### `ERASE_DEVICE`

!> **Warning:** Erases all content and settings on every listed device. **This cannot be undone:** anything on the device that is not backed up elsewhere is gone. The device restarts into Setup Assistant. `preserve_data_plan` keeps its cellular data plan, and `disallow_proximity_setup` stops the erased device from being set up by proximity. Apple refuses the command for devices with the `BYOD` enrollment type and while an erase is already pending.

This worked example scopes the erase to an explicit list, narrowed by one `axm_mdm_devices` lookup per serial number. A serial number that is mistyped, belongs to another product family, is managed by a third-party MDM server or has left the organization drops out rather than widening the command or being rejected, and if nothing is left the action refuses to run (it needs at least one serial number).

```terraform
# ERASE_DEVICE erases all content and settings and cannot be undone. List the devices explicitly and look each one up: axm_mdm_devices returns a device only if it is enrolled in Apple's built-in device management (the only devices commands reach), so a typo, a device on a third-party MDM server or one that has left the organization drops out instead of widening the command. If nothing matches, serial_numbers is empty and the action refuses to run.
locals {
  iphones_to_erase = ["F2LXK1AAHG7F", "F2LXK1BBHG7G"]
}

data "axm_mdm_devices" "iphones_to_erase" {
  for_each       = toset(local.iphones_to_erase)
  serial_number  = each.value
  product_family = "PRODUCT_FAMILY_IPHONE"
}

# Invoke only on demand, never from an action_trigger:
#   terraform plan  -invoke=action.axm_mdm_command_execution.erase_returned_iphones
#   terraform apply -invoke=action.axm_mdm_command_execution.erase_returned_iphones
action "axm_mdm_command_execution" "erase_returned_iphones" {
  config {
    command_type             = "ERASE_DEVICE"
    serial_numbers           = flatten([for lookup in data.axm_mdm_devices.iphones_to_erase : lookup.devices[*].serial_number])
    preserve_data_plan       = false
    disallow_proximity_setup = true
  }
}
```

### `CLEAR_PASSCODE`

!> **Warning:** Removes the passcode from a supervised iPhone or iPad. Until a passcode is set again on the device (by its user, or because a passcode policy requires one), anyone holding it can unlock it and reach its data. **The action cannot restore the old passcode.** The device needs a passcode and an escrowed unlock token and must not be in Lost Mode, and Apple refuses the command for devices with the `BYOD` enrollment type. For a lost device, use `ENABLE_LOST_MODE` instead. Send it to one device at a time.

```terraform
# CLEAR_PASSCODE removes the passcode from a supervised iPhone or iPad, leaving it open to whoever holds it. Target one device at a time, by serial number.
action "axm_mdm_command_execution" "clear_passcode" {
  config {
    command_type   = "CLEAR_PASSCODE"
    serial_numbers = ["DMPXK2CCJF8H"]
  }
}
```

### `SET_RECOVERY_LOCK`

!> **Warning:** Sets or changes the recovery lock password on a Mac with Apple silicon. Starting that Mac in recoveryOS then requires the password. **It can be changed later only with another `SET_RECOVERY_LOCK` that supplies it as `current_password`, and Terraform keeps no copy.** Store the password (for example in a secrets manager you read through an ephemeral resource) before sending it; if it is lost, recoveryOS on those Macs needs a password nobody knows, and getting back in generally means erasing the Mac, for example with a DFU restore from Apple Configurator.

```terraform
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
```

### `SET_FIRMWARE_PASSWORD`

!> **Warning:** Sets or changes the firmware password on an Intel-based Mac. Starting that Mac from any other disk or in recovery then requires the password. **Changing or removing it later needs the current password, and Terraform keeps no copy;** Apple's support guidance for a forgotten firmware password is an in-person service appointment. Store the password before sending it. Apple documents both `new_password` ("the new password to set") and `password` ("a password value") for this command; the action requires `new_password` and passes `password` through when set.

```terraform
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
```

<!-- action schema generated by tfplugindocs -->
## Schema

### Required

- `command_type` (String) The command to send, one of Apple's MdmCommandType values: `DEVICE_LOCK` locks a Mac or Apple Vision Pro, with an optional message and phone number; a locked Mac needs a PIN to unlock, which this API neither takes nor returns. `ERASE_DEVICE` erases all content and settings (irreversible). `CLEAR_PASSCODE` removes the passcode from a supervised iPhone or iPad (leaves it unlocked). `SET_RECOVERY_LOCK` sets or changes the recovery lock password on a Mac with Apple silicon. `ROTATE_FILE_VAULT_KEY` rotates a Mac's FileVault recovery key. `SET_FIRMWARE_PASSWORD` sets or changes the firmware password on an Intel-based Mac. `ENABLE_LOST_MODE` puts a supervised iPhone or iPad in Lost Mode (requires `message`, `phone_number`, or both). `DISABLE_LOST_MODE` takes an iPhone or iPad out of Lost Mode. `PLAY_LOST_MODE_SOUND` plays a sound on an iPhone or iPad in Lost Mode. Apple refuses `DEVICE_LOCK`, `ERASE_DEVICE`, `CLEAR_PASSCODE` and the Lost Mode commands for devices with the `BYOD` enrollment type, refuses `DEVICE_LOCK` while a lock is pending or when the device is already locked, and a device in Lost Mode rejects every other command (error 12078) until Lost Mode is disabled.
- `serial_numbers` (Set of String) The serial numbers of the devices to send the command to, between 1 and 100 (Apple's limit). They can come from any expression, including data sources such as `axm_mdm_devices` or `axm_org_devices`; scope destructive commands carefully, as this page describes.

### Optional

> **NOTE**: [Write-only arguments](https://developer.hashicorp.com/terraform/language/resources/ephemeral#write-only-arguments) are supported in Terraform 1.11 and later.

- `current_password` (String, [Write-only](https://developer.hashicorp.com/terraform/language/resources/ephemeral#write-only-arguments)) The current password, if one is already set. Applies to `SET_RECOVERY_LOCK` and `SET_FIRMWARE_PASSWORD`. Write-only: it is sent only to Apple, never stored in state and redacted from the provider's logs. Pass it as an ephemeral value (an ephemeral variable or ephemeral resource) to keep it out of saved plan files too.
- `disallow_proximity_setup` (Boolean) Whether to prevent the erased device from using proximity setup. Applies to `ERASE_DEVICE`.
- `footnote` (String) A footnote to show on the device's Lock Screen. Applies to `ENABLE_LOST_MODE`.
- `key_type` (String) The type of FileVault key to rotate, passed to Apple as is (Apple does not list the values). Applies to `ROTATE_FILE_VAULT_KEY`.
- `message` (String) A message to show on the device's Lock Screen. Applies to `DEVICE_LOCK` and `ENABLE_LOST_MODE`. `ENABLE_LOST_MODE` requires `message`, `phone_number`, or both. Must not be empty.
- `new_password` (String, [Write-only](https://developer.hashicorp.com/terraform/language/resources/ephemeral#write-only-arguments)) The password to set. Applies to `SET_RECOVERY_LOCK` and `SET_FIRMWARE_PASSWORD`. The provider requires it for both, although Apple marks no parameter as required. An empty string is sent to Apple as is; whether Apple then clears the password, as the MDM protocol does for a recovery lock, has not been checked. Write-only: it is sent only to Apple, never stored in state and redacted from the provider's logs. Pass it as an ephemeral value (an ephemeral variable or ephemeral resource) to keep it out of saved plan files too.
- `password` (String, [Write-only](https://developer.hashicorp.com/terraform/language/resources/ephemeral#write-only-arguments)) Apple's `password` parameter, which Apple describes only as "a password value". Applies to `SET_FIRMWARE_PASSWORD`. Write-only: it is sent only to Apple, never stored in state and redacted from the provider's logs. Pass it as an ephemeral value (an ephemeral variable or ephemeral resource) to keep it out of saved plan files too.
- `phone_number` (String) A phone number to show on the device's Lock Screen. Applies to `DEVICE_LOCK` and `ENABLE_LOST_MODE`. Must not be empty.
- `preserve_data_plan` (Boolean) Whether to keep the cellular data plan when erasing the device. Applies to `ERASE_DEVICE`.
- `timeouts` (Attributes) (see [below for nested schema](#nestedatt--timeouts))

<a id="nestedatt--timeouts"></a>
### Nested Schema for `timeouts`

Optional:

- `invoke` (String) How long to wait for Apple to accept the command and for every device to answer, as a duration such as "30m". Defaults to 10 minutes. A device that is offline answers when it next checks in; when the timeout passes first, the action fails but Apple keeps the command queued.
