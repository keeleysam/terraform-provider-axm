---
page_title: "axm_org_device_release Action - terraform-provider-axm"
subcategory: ""
description: |-
  Releases devices from the organization (Apple Business API 2.4, a RELEASE_DEVICES organization device activity) and waits until Apple has finished. Releasing permanently removes the devices from the organization and cannot be undone: Apple removes their device enrollment assignments, unenrolls them from the built-in device management service and removes them from blueprints. Putting a device back needs the reseller (for a device bought through one) or Apple Configurator; this provider and Apple's API cannot do it. There is no confirmation step: the action releases whatever serial numbers its configuration produces. Read the warning on this page before using it. The action fails if Apple fails to release any device, naming each one. Run it with terraform apply -invoke=action.axm_org_device_release.<name> or from an action_trigger. Requires scope = "business.api".
---

# axm_org_device_release (Action)

!> **Warning: releasing devices is permanent.** Release removes each device from your organization for good. Apple removes its device enrollment assignments, unenrolls it from the built-in device management service and removes it from blueprints. **The action cannot undo this, and neither can Apple's API.** Getting a device back into the organization needs the reseller it was bought from (for a device bought through one) or Apple Configurator. Apple documents what release does to devices on its built-in device management service; a device enrolled in a third-party MDM server most likely stays enrolled there until it is erased, and after that it no longer enrolls automatically.

Releases devices from the organization (Apple Business API 2.4, a `RELEASE_DEVICES` organization device activity) and waits until Apple has finished. **Releasing permanently removes the devices from the organization and cannot be undone:** Apple removes their device enrollment assignments, unenrolls them from the built-in device management service and removes them from blueprints. Putting a device back needs the reseller (for a device bought through one) or Apple Configurator; this provider and Apple's API cannot do it. There is no confirmation step: the action releases whatever serial numbers its configuration produces. Read the warning on this page before using it. The action fails if Apple fails to release any device, naming each one. Run it with `terraform apply -invoke=action.axm_org_device_release.<name>` or from an `action_trigger`. Requires `scope = "business.api"`.

## Before releasing devices

- **No confirmation step.** The action releases whatever serial numbers its configuration produces, whether they are typed in or come from a data source or any other expression. Check the list before releasing: `terraform plan -invoke=action.axm_org_device_release.<name>` shows every serial number, and `terraform apply -invoke=...` shows the same and asks for approval unless you pass `-auto-approve`.
- **Scope the list so it can only shrink.** List the serial numbers explicitly and, when you read them through a data source, filter `axm_org_devices` by `serial_number` (and, for extra safety, by `status` or `product_family`). A typo, or a device that has already left the organization, then drops out instead of widening the release. Never feed this action from a broad filter such as a product family, a purchase source or a date range alone. If nothing matches, `serial_numbers` is empty and the action refuses to run.
- **`action_trigger` fires during ordinary applies.** An `action_trigger` in a resource's `lifecycle` block runs the action in a normal `terraform apply` whenever its events happen (`after_create`, `after_update` and so on), including when the resource is replaced or someone's unrelated change touches it. Attached to this action, that is a release during a routine apply. Invoke it only with `-invoke`.
- **Check Activation Lock first.** A released device that is still Activation Locked can be very hard to recover. Check it with the `axm_org_device_activation_lock_status` data source, and turn it off before releasing.
- **Up to 100 devices per invocation.** Apple documents no limit for release activities; the action reuses the 100 that Apple documents for device commands. Split a larger list across invocations.
- **The action waits for Apple.** It fails when Apple refuses the request (nothing is released; if the request fails without an answer from Apple, for example a timeout, it may still have reached Apple and the message says how to check), when Apple finishes with an error for any device (the message names each failed serial number, and the devices that did not fail may have been released), or when the timeout passes first. After a timeout or a cancellation Apple keeps working on the activity, so devices can still be released afterwards. The message names the activity, which you can look up with the `axm_org_device_activity` data source; a released device reads back with `released_from_org_date_time` set in the `axm_org_device` data source.

## Example Usage

```terraform
# Releasing a device removes it from the organization permanently. List the devices explicitly: filtering axm_org_devices by serial_number can only narrow this list, so a typo or a device that has already left the organization drops out instead of widening the release. Filtering on status as well keeps a device that is still assigned to a device management service out of it. If nothing matches, serial_numbers is empty and the action refuses to run.
locals {
  retired_serial_numbers = ["F2LXK1AAHG7F", "F2LXK1BBHG7G"]
}

data "axm_org_devices" "retired" {
  serial_number = local.retired_serial_numbers
  status        = ["UNASSIGNED"]
}

# Invoke only on demand, never from an action_trigger:
#   terraform plan  -invoke=action.axm_org_device_release.retired
#   terraform apply -invoke=action.axm_org_device_release.retired
action "axm_org_device_release" "retired" {
  config {
    serial_numbers = [for d in data.axm_org_devices.retired.devices : d.serial_number]
  }
}
```

<!-- action schema generated by tfplugindocs -->
## Schema

### Required

- `serial_numbers` (Set of String) The serial numbers of the devices to release, between 1 and 100 per invocation (Apple documents no limit for release activities, so the action uses the 100 that Apple documents for device commands). They can come from any expression, including data sources such as `axm_org_devices`; scope them carefully, as this page describes.

### Optional

- `timeouts` (Attributes) (see [below for nested schema](#nestedatt--timeouts))

<a id="nestedatt--timeouts"></a>
### Nested Schema for `timeouts`

Optional:

- `invoke` (String) How long to wait for Apple to accept the request and finish releasing the devices, as a duration such as "30m". Defaults to 10 minutes. When the timeout passes first the action fails, but Apple keeps working on the activity, so the devices may still be released afterwards.
