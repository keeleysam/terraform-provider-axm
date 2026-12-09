---
page_title: "Using Actions"
subcategory: ""
description: |-
  How to invoke the axm provider's actions (device commands, device release, webhook ping and redelivery), what action_trigger does, and how to keep destructive operations from running by accident.
---

# Using Actions

Some Apple Business API operations happen once and leave nothing to manage afterwards: sending a command to a device, releasing a device from the organization, pinging a webhook, redelivering a webhook event. The provider offers them as Terraform actions (Terraform 1.14 or later). An action has no state. It runs only when you invoke it or when an `action_trigger` you wrote fires, and fails if Apple reports a failure. The device command and release actions wait for Apple to finish and fail if any single device fails; the webhook actions only wait for Apple to take the request (see [Waiting, timeouts and failures](#waiting-timeouts-and-failures)).

Requirements:

- Terraform 1.14 or later.
- `scope = "business.api"`: none of the actions is available with `school.api`.
- An API account whose role allows the operation (see [The API account's role](../guides/authentication#the-api-accounts-role)).
- For device commands, devices enrolled in Apple Business's built-in device management. Apple rejects serial numbers of devices managed by another MDM server.

| Action | What it does | Can it be undone? |
|---|---|---|
| [`axm_mdm_command_execution`](../actions/mdm_command_execution) | Sends one device management command to up to 100 devices on Apple's built-in device management | Depends on the command: four [destructive command types](../actions/mdm_command_execution#destructive-command-types) cannot be undone or can lock people out, and the others still change the device |
| [`axm_org_device_release`](../actions/org_device_release) | Releases up to 100 devices from the organization | **No.** Re-adding a device needs its reseller or Apple Configurator |
| [`axm_webhook_ping`](../actions/webhook_ping) | Asks Apple to send a ping event to a webhook's URL | Nothing to undo |
| [`axm_webhook_redelivery`](../actions/webhook_redelivery) | Asks Apple to send an earlier webhook delivery's event again | Nothing to undo |

These four operations (device commands such as erase, release, ping and redelivery) run only through actions; no resource runs them as a side effect. Some resources do change devices in other ways, which their pages describe: adding a device to a blueprint moves it to Apple's built-in device management server, and destroying an `axm_org_device_assigned_server` unassigns the device.

## Invoking an action

An action is declared with an `action` block and run with `-invoke`:

```terraform
action "axm_webhook_ping" "device_changes" {
  config {
    webhook_id = axm_webhook.device_changes.id
  }
}
```

```shell
terraform plan  -invoke=action.axm_webhook_ping.device_changes
terraform apply -invoke=action.axm_webhook_ping.device_changes
```

What Terraform 1.14 does with `-invoke` (checked against the provider):

- **The plan shows the action's arguments.** Both `terraform plan -invoke` and `terraform apply -invoke` print the action's `config` with its values, including every serial number. Write-only arguments such as passwords show as `(write-only attribute)`.
- **Apply asks for approval.** `terraform apply -invoke` then asks "Would you like to invoke the specified actions?" and runs the action only if you type `yes`. Anything else cancels it. `-auto-approve` skips the question; without a terminal and without `-auto-approve`, apply fails before invoking anything.
- **Only the action runs.** Other pending changes in the configuration are neither planned nor applied by an `-invoke` run.
- **One action per run.** Terraform accepts a single `-invoke` per command. For an action with `count` or `for_each`, `-invoke=action.<type>.<name>` runs every instance, and `-invoke='action.<type>.<name>["key"]'` runs one.
- **Its arguments must be known.** An action whose `config` refers to a resource that has not been created yet fails with "Partially applied configuration". Apply the configuration first, then invoke the action.

## `action_trigger`

An `action_trigger` in a resource's `lifecycle` block runs actions during an ordinary `terraform apply` when that resource changes:

```terraform
resource "axm_webhook" "device_changes" {
  # ...

  lifecycle {
    action_trigger {
      events  = [after_create, after_update]
      actions = [action.axm_webhook_ping.device_changes]
    }
  }
}
```

- The events are `before_create`, `after_create`, `before_update` and `after_update`. Terraform 1.14 has no destroy events.
- The plan lists triggered actions under the resource, with their arguments, and the apply runs them without a separate question: approving the plan approves them.
- They fire on every matching change, including changes someone else makes to the resource for an unrelated reason, and a replacement (including `terraform apply -replace`) counts as a create.

That makes `action_trigger` a good fit for harmless follow-ups such as pinging a webhook after changing it, and a dangerous place for anything destructive.

!> **Never attach `axm_org_device_release` or a destructive command type of `axm_mdm_command_execution` to an `action_trigger`.** Approving an ordinary plan would then release or erase devices. Run those only with `-invoke`.

## Running destructive actions safely

The release action and the destructive command types have no confirmation attribute and no gate: they act on whatever serial numbers their configuration produces. Each one's page has a warning saying exactly what happens to the devices; read it first. Then:

- **Scope the serial numbers so the list can only shrink.** List them explicitly. If you read them through a data source, look each one up by `serial_number` (with `axm_mdm_devices` for device commands, which returns only devices the command can reach, or `axm_org_devices` for a release), adding `product_family` or `status` for extra safety, so a typo or a device that has left the organization drops out instead of widening the list. Never feed a destructive action from a broad filter such as a product family, an OS version or a date range alone. If nothing matches, `serial_numbers` is empty and the action refuses to run.
- **Review before approving.** Run `terraform plan -invoke` and check every serial number, then run `terraform apply -invoke` without `-auto-approve` and check them again at the prompt.
- **Keep them out of automation.** Do not give a pipeline an `apply -invoke ... -auto-approve` step for a destructive action, and do not trigger them from `action_trigger`.
- **Passwords as ephemeral values.** `new_password`, `current_password` and `password` on `axm_mdm_command_execution` are write-only and redacted from the provider's logs. Pass them from an ephemeral variable or an ephemeral resource so they never appear in plans; a literal or an ordinary variable ends up in a saved plan file. Store a recovery lock or firmware password somewhere safe before sending it: Terraform keeps no copy.

```terraform
# Erase two returned iPhones, and only those two.
locals {
  iphones_to_erase = ["F2LXK1AAHG7F", "F2LXK1BBHG7G"]
}

# axm_mdm_devices returns a device only if it is enrolled in Apple's built-in device management, the only devices commands reach.
data "axm_mdm_devices" "iphones_to_erase" {
  for_each       = toset(local.iphones_to_erase)
  serial_number  = each.value
  product_family = "PRODUCT_FAMILY_IPHONE"
}

# terraform plan  -invoke=action.axm_mdm_command_execution.erase_returned_iphones
# terraform apply -invoke=action.axm_mdm_command_execution.erase_returned_iphones
action "axm_mdm_command_execution" "erase_returned_iphones" {
  config {
    command_type   = "ERASE_DEVICE"
    serial_numbers = flatten([for lookup in data.axm_mdm_devices.iphones_to_erase : lookup.devices[*].serial_number])
  }
}
```

## Waiting, timeouts and failures

How long each action waits:

| Action | Waits for | Fails when | `timeouts.invoke` default |
|---|---|---|---|
| `axm_mdm_command_execution` | every device to answer | Apple rejects a serial number, a device reports an error, or a device has not answered in time; the error names each serial number | 10 minutes |
| `axm_org_device_release` | Apple to finish the release activity | Apple refuses the request or fails any device, naming each one | 10 minutes |
| `axm_webhook_ping` | Apple to accept the ping, not its delivery | Apple refuses the request; an unreachable endpoint still succeeds, so check the delivery with `axm_webhook_deliveries` | 5 minutes |
| `axm_webhook_redelivery` | Apple to accept the redelivery | Apple reports the new delivery as `FAILED`; a `PENDING` delivery is not waited for | 5 minutes |

Apple handles each device separately: when a command or release fails for some devices, the others may still have received the command or been released. Treat a failed run of a destructive action as having happened on every device the error does not name.

A timeout or a Ctrl-C stops Terraform waiting, not Apple. A device that is offline runs a queued command when it next checks in, and a release activity keeps going. The error names the command execution or the activity, so you can look up the outcome later with the `axm_mdm_command_execution` or `axm_org_device_activity` data source.
