---
page_title: "axm Provider Version 2.0 Upgrade Guide"
subcategory: ""
description: |-
  How to move a configuration and its state from the 1.x axm provider to 2.0, step by step, and how to roll back.
---

# axm Provider Version 2.0 Upgrade Guide

Version 2.0 makes every resource match one Apple Business API object, with attribute names taken from Apple's field names. The rule behind every change is that a resource never changes anything it does not own: in 1.x, renaming an MDM server could unassign its devices, any change to a blueprint could detach members added in Apple Business, and destroying a server unassigned every device on it. None of that can happen in 2.0, but configurations and state written for 1.x need the changes below.

Follow the [upgrade steps](#upgrade-steps) in order; the sections after them are the reference for each change. Most steps are edits to configuration; the few that touch state are called out. An upgrade done as described sends nothing to Apple on the first apply apart from what your configuration deliberately changes.

## Summary of breaking changes

| 1.x | 2.0 | Section |
|---|---|---|
| No declared minimum (tested with 1.13 and 1.14) | Terraform 1.14 or later | [Terraform version](#terraform-114-or-later) |
| `axm_device_management_service` resource | `axm_mdm_server` (server only), moved with a `moved` block | [MDM servers](#axm_device_management_service-becomes-axm_mdm_server) |
| `allow_release` left out means the server's setting is left alone | `enable_mdm_disown_flag` left out means Apple's default, `true` | [MDM servers](#axm_device_management_service-becomes-axm_mdm_server) |
| `device_ids` and `migrated_devices` on the server | one `axm_org_device_assigned_server` per device, adopted with `import` blocks | [Device assignments](#device-assignments-become-axm_org_device_assigned_server) |
| `axm_default_device_assignment` resource | `default_product_families` on `axm_mdm_server` | [Default device types](#axm_default_device_assignment-is-removed) |
| `axm_device_management_service` list resource | `axm_mdm_server` list resource | [MDM servers](#axm_device_management_service-becomes-axm_mdm_server) |
| `device_ids` on `axm_blueprint`, every relationship set computed | `org_device_ids`; only sets written in config are managed | [Blueprints](#axm_blueprint-manages-only-the-sets-in-config) |
| `configuration_profile` optional on `axm_configuration` | Required; `filename` must end in `.mobileconfig` | [Configurations](#axm_configuration-requires-configuration_profile) |
| `axm_webhook` | No configuration change; import by identity, `event_types` compared as a set | [Webhooks](#axm_webhook) |
| 1.x data source names | Apple API names, some attributes renamed | [Data sources](#data-sources) |
| Token and client assertion cached under `$TMPDIR/.axm/cache` | Nothing written to disk | [Provider configuration](#provider-configuration-and-credentials) |

## Upgrade steps

Do these in order. Steps 1 to 5 still use 1.x; step 6 is the first that installs 2.0.

1. **Upgrade Terraform to 1.14 or later** (see [Terraform version](#terraform-114-or-later)).
2. **Start from an empty plan.** With the 1.x provider still installed, run `terraform plan` and apply or revert anything it shows, so the upgrade plan shows only what the upgrade changes.
3. **Save a copy of your state:** `terraform state pull > pre-2.0.tfstate`. Keep it until the upgrade is applied and checked; it is what you restore to [roll back](#if-something-goes-wrong).
4. **Agree on a time with everyone who applies this configuration.** Once 2.0 has applied, the state holds resource types 1.x does not know, so a pipeline or colleague still on 1.x fails until they upgrade too. Upgrade every workspace and pipeline that shares the configuration together.
5. **Remove `axm_default_device_assignment` from state and config, if you use it.** List the instances with `terraform state list | grep axm_default_device_assignment`, run `terraform state rm` for each (for example `terraform state rm axm_default_device_assignment.org`) and delete the resource from config. This must happen before the first plan with 2.0, which otherwise fails; it does not contact Apple and leaves every default device type as it is. See [Default device types](#axm_default_device_assignment-is-removed).
6. **Pin the 2.x provider and install it.** Keep the `source` you use today and change only the version constraint, then run `terraform init -upgrade`:

   ```terraform
   terraform {
     required_version = ">= 1.14"

     required_providers {
       axm = {
         source  = "..." # keep your current source
         version = "~> 2.0"
       }
     }
   }
   ```

7. **Edit the configuration** using the reference sections below: rename `axm_device_management_service` to `axm_mdm_server` with a `moved` block and its new attribute names, add `import` blocks for device assignments you keep managing, move default device types to `default_product_families`, rename `device_ids` on blueprints, add `configuration_profile` where it is missing, and rename every data source.
8. **Plan and review.** Each plan requests access tokens, and Apple throttles an API account after about 20 token requests in 5 minutes; if you expect many plan runs, fetch one token first and reuse it, as described in the [authentication guide](../guides/authentication#supplying-an-access-token). The first plan should show only:
   - each moved server as moved and updated in place, adding `server_certificate_wo_version` and `server_certificate_sha256` to state;
   - each imported device assignment as an import with no change;
   - blueprint relationship sets that are not in your config going to null (state only);
   - `enable_mdm_disown_flag` changing to `true` on a server whose config leaves it out while Apple has `false` (add `enable_mdm_disown_flag = false` to keep it);
   - changes you made on purpose.

   Stop and fix the config if the plan wants to destroy or replace anything, or to update a device assignment you only meant to import.
9. **Apply**, then run `terraform plan` again and check that it is empty.
10. **Clean up.** Delete the `import` blocks: once the apply has recorded the devices they do nothing. Keep each `moved` block until every workspace that uses this configuration (for example every caller of a shared module) has applied it, then delete it too.

The provider prints a migration notice on every run, and its Registry page shows the same notice, about a future change of namespace. That is separate from this upgrade: finish the upgrade with your current `source` first, and follow the notice when you choose to.

## If something goes wrong

- **Before applying with 2.0:** nothing has changed in Apple or in state except the `terraform state rm` of step 5. Put the 1.x version constraint back, run `terraform init -upgrade`, and restore the saved state with `terraform state push -force pre-2.0.tfstate` (`-force` because the state's serial has moved on).
- **After applying with 2.0:** 1.x cannot read the upgraded state, since it has no `axm_mdm_server` or `axm_org_device_assigned_server` types. Restore the saved state the same way (or with your backend's state versioning) and pin the last 1.x version you used. Restoring state does not undo anything the apply sent to Apple; an upgrade done as described sends nothing beyond the changes your config made on purpose, and the next 1.x plan shows those as drift.

## Terraform 1.14 or later

2.0 uses write-only attributes (Terraform 1.11), resource identity (1.12), and actions and list resources (1.14), together with `moved` blocks between resource types. It is tested only with 1.14 and later, and the examples declare `required_version = ">= 1.14"`. The provider does not check the Terraform version itself: an older Terraform still loads it, but configurations that use those features fail to validate, and the identity and write-only behavior this guide relies on is missing.

## `axm_device_management_service` becomes `axm_mdm_server`

`axm_mdm_server` manages the API's `mdmServers` object and nothing else. It never assigns, unassigns or lists devices, so assignments made by your MDM, by the portal or by default device types are left alone.

In short: the server moves to `axm_mdm_server` with a `moved` block, its `device_ids` and `migrated_devices` become `axm_org_device_assigned_server` resources adopted with `import` blocks (or are left to your MDM), and `axm_default_device_assignment` is removed from state and replaced by `default_product_families` on the server.

Attribute changes:

| 1.x `axm_device_management_service` | 2.0 `axm_mdm_server` |
|---|---|
| `name` | `server_name` |
| `allow_release` (left alone when omitted) | `enable_mdm_disown_flag`; when omitted, Apple's default `true` applies and a server set to `false` shows as drift |
| `server_certificate = { name, data }` | `server_certificate_name`, write-only `server_certificate_wo` and `server_certificate_wo_version`; read-only `server_certificate_sha256` |
| `type` | `server_type` |
| `default_product_families` (read-only) | `default_product_families` (optional set you can manage, see [below](#axm_default_device_assignment-is-removed)) |
| `device_ids`, `migrated_devices` | removed: see [device assignments](#device-assignments-become-axm_org_device_assigned_server) |
| `device_count` | removed, because Apple's API rejects the field. Count the serial numbers from the `axm_mdm_server_devices` data source instead. |

Destroy also changed: in 1.x destroying a server unassigned every device on it, while in 2.0 destroy fails with the number of assigned devices and Apple's server is left as it is. Unassign the devices first (for example by destroying their `axm_org_device_assigned_server` resources). Destroy still clears the server's own default device types, since Apple refuses to delete a server that is the default for one.

Changing a server needs `scope = "business.api"`. With `school.api`, 1.x refused only to create a server and silently skipped changes to an imported one; 2.0 refuses any plan that creates, changes or deletes an `axm_mdm_server`. An Apple School Manager configuration that imported servers in 1.x to manage their devices should drop the server resources from state with `terraform state rm` (which does not contact Apple) and from config, read the servers with the `axm_mdm_server` data source instead, and manage assignments with `axm_org_device_assigned_server`, which works with either scope.

Rename the resource, update its attributes and add a `moved` block. The provider converts the 1.x state without calling Apple:

```terraform
# 1.x
resource "axm_device_management_service" "fleet" {
  name = "Fleet - Production"

  server_certificate = {
    name = "PublicKey.pem"
    data = filebase64("${path.module}/PublicKey.pem")
  }

  allow_release = false

  device_ids = ["FAKE000ABC123", "FAKE111DEF456"]
}
```

```terraform
# 2.0
moved {
  from = axm_device_management_service.fleet
  to   = axm_mdm_server.fleet
}

resource "axm_mdm_server" "fleet" {
  server_name = "Fleet - Production"

  # filebase64() of the same PEM or DER file still works, as does PEM text.
  server_certificate_wo         = filebase64("${path.module}/PublicKey.pem")
  server_certificate_name       = "PublicKey.pem"
  server_certificate_wo_version = 1

  enable_mdm_disown_flag = false
}
```

The plan shows `axm_mdm_server.fleet` as moved from `axm_device_management_service.fleet` and updated in place, adding `server_certificate_wo_version` and `server_certificate_sha256` to state. Applying it records them and sends nothing to Apple.

Servers you did not manage in 1.x (for example ones created in the portal) can be imported with an `import` block whose `id` is the server ID, which the `axm_mdm_servers` data source lists. Importing sends nothing to Apple, and the certificate is adopted the same way as after a move. The `axm_device_management_service` list resource is renamed `axm_mdm_server`, and its `name` and `name_contains` filters are renamed `server_name` and `server_name_contains`.

### The server certificate and the ADE token

!> **Sending a certificate resets the server's ADE token.** Any certificate update sent to Apple resets it immediately, even when it sends the identical certificate again. Until you download a new token from Apple Business and upload it to your MDM, the MDM can no longer sync with Apple.

So the provider sends the certificate only when it has to:

- **At create.** `server_certificate_wo` is required when creating a server.
- **When `server_certificate_wo_version` changes from a value already recorded in state.** This is how you rotate the certificate: bump the version. The plan warns that the certificate will be replaced and shows the new certificate's `server_certificate_sha256`.
- **Never on adoption.** After a `moved` block or an `import`, state has no version yet, so the first version in config is recorded without sending anything. An upgrade can therefore never rotate the certificate by itself, even if the certificate in config differs from the one Apple has. The same holds if you leave the certificate attributes out after the move and add them later: the first version recorded is always adopted, and only a later bump sends the certificate.

`server_certificate_wo` is write-only, so it is never stored in state or plan files. It must hold exactly one certificate (PEM text, or base64 of a PEM or DER file) and nothing else; a file that also contains a private key or a chain is rejected. Avoid a `server_certificate_wo_version` that is unknown until apply (for example one computed from another resource); the plan then warns that the certificate may be replaced.

## Device assignments become `axm_org_device_assigned_server`

Apple has no assignment object: a device's server is the `assignedServer` relationship, changed only through asynchronous organization device activities. 2.0 models it as one `axm_org_device_assigned_server` per device, which submits the activity and waits for it. This is the one resource that does not match an Apple object one to one, and its documentation explains why.

The `moved` block drops `device_ids` and `migrated_devices` from state and does not touch the devices: they stay assigned. You then choose:

- **Stop managing assignments in Terraform.** Remove `device_ids` and `migrated_devices` from config and you are done. Your MDM, the portal or default device types keep handling assignment.
- **Keep managing them.** Adopt each device with an `import` block. Importing sends nothing to Apple.

```terraform
locals {
  # The serial numbers that were in device_ids in 1.x.
  fleet_serial_numbers = toset(["FAKE000ABC123", "FAKE111DEF456"])
}

import {
  for_each = local.fleet_serial_numbers
  to       = axm_org_device_assigned_server.fleet[each.key]
  id       = each.key
}

resource "axm_org_device_assigned_server" "fleet" {
  for_each      = local.fleet_serial_numbers
  serial_number = each.key
  mdm_server_id = axm_mdm_server.fleet.id
}
```

Use a literal list (or a variable) for the `for_each`. Terraform needs the keys of an `import` block's `for_each` at plan time, and a data source such as `axm_mdm_server_devices` that depends on the server being moved is only read during apply.

Devices that were in `migrated_devices` need their deadline as well:

```terraform
resource "axm_org_device_assigned_server" "migrating_mac" {
  serial_number          = "C02ABCDE5678"
  mdm_server_id          = axm_mdm_server.fleet.id
  mdm_migration_deadline = "2027-03-01T17:00:00Z" # the 1.x migration_deadline
}
```

~> **Carry migration deadlines over.** If you import a device whose MDM migration is still in progress and leave `mdm_migration_deadline` out, the first apply cancels the migration (`CANCEL_MDM_MIGRATION`) and, if Apple still reports the device on its old server, reassigns it at once with `ASSIGN_DEVICES` instead of at the deadline. Carry each device's 1.x `migration_deadline` over to `mdm_migration_deadline`.

After the import, destroying one of these resources unassigns that device, but only if it is still on the server Terraform assigned it to; a device moved elsewhere outside Terraform is left where it is. Each resource submits its own activity, so for very large fleets assignment is better left to your MDM or a separate process.

## `axm_default_device_assignment` is removed

Default device types are a field of Apple's `mdmServers` object, so they now live on the server as `default_product_families`. A device type can be the default on only one server.

**Remove the old resource from state before planning with 2.0** ([step 5](#upgrade-steps)). 2.0 has no schema for `axm_default_device_assignment`, so a state that still contains it fails every plan with `no schema available for axm_default_device_assignment.<name> while reading state`. A `removed` block cannot help after the upgrade for the same reason. Run this for each instance and delete the resource from config; it does not contact Apple, and works with 1.x or 2.0 installed (checked with Terraform 1.14):

```shell
terraform state rm axm_default_device_assignment.org
```

This only forgets the resource; Apple keeps every default device type as it is. If you are still on 1.x, deleting the resource from config and applying does the same: 1.x's destroy of this resource only removes it from state and sends nothing to Apple. Then set `default_product_families` on each server you manage, using these values:

| 1.x attribute | 2.0 value |
|---|---|
| `apple_tv` | `APPLE_TV` |
| `apple_vision_pro` | `VISION` |
| `ipad` | `IPAD` |
| `iphone` | `IPHONE` |
| `ipod` | `IPOD` |
| `mac` | `MAC` |
| `watch` | `WATCH` |

```terraform
# 1.x
resource "axm_default_device_assignment" "org" {
  mac    = axm_device_management_service.jamf_pro.id
  iphone = axm_device_management_service.jamf_pro.id
  ipad   = axm_device_management_service.jamf_school.id
}
```

```terraform
# 2.0
resource "axm_mdm_server" "jamf_pro" {
  server_name              = "Jamf Pro - Production"
  default_product_families = ["MAC", "IPHONE"]
  # ...
}

resource "axm_mdm_server" "jamf_school" {
  server_name              = "Jamf School"
  default_product_families = ["IPAD"]
  # ...
}
```

Leaving `default_product_families` out of a server's config leaves its defaults alone, and an empty set clears them. If the sets match what Apple already has, the plan shows no change.

**Moving a device type to another server takes two applies.** Remove it from the server that holds it and apply, then add it to the other server and apply again. If you try it in one step, Apple refuses with a 409 and the provider reports, for example:

```text
Default product family held by another MDM server

Device type MAC is already the default on MDM server Jamf Pro - Production (<server ID>). Remove it from that server's default_product_families first, then apply again.
```

## `axm_blueprint` manages only the sets in config

- `device_ids` is renamed `org_device_ids`. Rename it in config; existing state is upgraded automatically.
- The six relationship sets (`app_ids`, `configuration_ids`, `package_ids`, `org_device_ids`, `user_ids`, `user_group_ids`) are now only managed when written in config. A set left out of config is never sent, read or changed, so members attached in Apple Business stay attached. A set written in config is the complete member list, and members not listed are removed, including ones attached in Apple Business.
- Creating a blueprint needs at least one of `org_device_ids`, `user_ids` or `user_group_ids`, and at least one of `app_ids`, `package_ids` or `configuration_ids`, because Apple refuses it otherwise. Both are now checked at plan time.
- `description` works as in 1.x: leaving it out of config means the blueprint has no description, so a description set in Apple Business but not in your config is cleared, and adding it to config keeps it. The one change is that `description = ""` is now refused at plan time (1.x failed at apply with an inconsistent result); omit `description` instead.

!> **Adding a device to a blueprint moves it to Apple's built-in device management server.** Apple assigns every device added through `org_device_ids` (at create or later) to the organization's built-in server ("Apple Business", server type `APPLE_MDM`), so a device managed by Jamf Pro, Fleet or another MDM server leaves that server. Removing the device from the blueprint, or deleting the blueprint, does not undo this. Use `axm_org_device_assigned_server` to move a device back, and keep devices managed elsewhere out of `org_device_ids`.

Because 1.x computed every set, the first plan after upgrading shows the sets that are not in your config going to null. That only drops them from state and sends nothing to Apple. Review that plan, and remove from config any set you do not want Terraform to manage before applying.

The `axm_blueprint` list resource fills in every relationship set in the configuration it generates (`terraform query -generate-config-out`), so applying generated config unchanged manages all six sets. Delete the sets you want left alone first.

## `axm_configuration` requires `configuration_profile`

The API only creates custom setting configurations and refuses one without a profile, so `configuration_profile` is now required. A 1.x config that left it out (for example after an import) fails validation until you add it. `filename` stays optional: Apple generates one from the ID when it is left out at create, and when it is left out later the name Apple has is kept. A `filename` you set must now end in `.mobileconfig`, as Apple requires. A profile that Apple returns reformatted (whitespace, key order or header, same property list) is not drift, including right after an import. An empty `configured_for_platforms` is now sent to Apple as an empty list; Apple does not document what that does.

`axm_configuration` now imports by identity as well as by ID.

## `axm_webhook`

`axm_webhook` needs no configuration change. It now imports by identity as well as by ID, and it compares `event_types` as a set, so reordering them is not a change.

## Data sources

Data sources are renamed to the Apple API objects they read. Update every `data` block and every reference to it.

| 1.x | 2.0 |
|---|---|
| `axm_device_management_service` | `axm_mdm_server` |
| `axm_device_management_services` | `axm_mdm_servers` |
| `axm_device_management_service_serial_numbers` | `axm_mdm_server_devices` |
| `axm_organization_device` | `axm_org_device` |
| `axm_organization_devices` | `axm_org_devices` |
| `axm_organization_device_applecare_coverage` | `axm_org_device_applecare_coverage` |
| `axm_organization_device_assigned_server_information` | `axm_org_device_assigned_server` |
| `axm_apple_device_management_device` | `axm_mdm_device` |
| `axm_apple_device_management_devices` | `axm_mdm_devices` |

Attribute changes:

- **`axm_mdm_server`:** `allow_release` is renamed `enable_mdm_disown_flag`. `device_count` is removed, because Apple rejects the field and it was always empty; count the serial numbers from `axm_mdm_server_devices` instead. `default_product_families` is now a set, as on the resource.
- **`axm_mdm_server_devices`:** the argument `server_id` is renamed `mdm_server_id`.
- **`axm_org_device_assigned_server`:** `server_id` is renamed `mdm_server_id`. When Apple answers 404 the read no longer fails; `mdm_server_id`, `server_name` and `server_type` are null instead. Apple returns 404 for a device with no assigned server, and a serial number it does not know is expected to return 404 as well (Apple documents 404 Not Found; not verified), so null fields do not prove that the device exists. Use `axm_org_device` for that.
- **`axm_org_device` and `axm_org_devices`:** `releaser_entity_type` and `releaser_id` are removed, because Apple does not return them. `released_from_org_date_time` is still there.
- **`axm_org_devices`:** new filters `serial_number`, `product_family`, `purchase_source_type`, `order_number` and `status`, each a set of strings (Apple accepts several values per filter), plus `added_to_org_date_time` and `order_date_time` ranges.
- **`axm_mdm_device`:** `is_filevault_enabled` is renamed `is_file_vault_enabled`. `storage_free_capacity` and `storage_total_capacity` are deprecated: they are in gigabytes, not bytes. Use `available_device_capacity_in_bytes` and `device_capacity_in_bytes`.
- **`axm_mdm_devices`:** new filters. Unlike `axm_org_devices`, the value filters (`serial_number`, `device_name`, `product_family`, `model_name`, `model`, `os_version`, `platform`, `device_capacity`, `enrollment_type`, `udid`, `build_version`, `bundle_id`, `app_name`, `app_version`) each take a single string, because Apple documents only single values here and model identifiers such as `Mac15,6` contain commas. The FileVault filter is `is_file_vault_enabled`.
- **`axm_blueprint`:** `device_ids` is renamed `org_device_ids`.
- Plural data sources now have a stable `id` instead of the current time, so reading them no longer shows as a change.

## Provider configuration and credentials

The provider block is unchanged: `client_id`, `key_id`, `private_key`, `team_id` and `scope` and their `AXM_*` environment variables work as before. What changed:

- 1.x cached the client assertion and access token in files under `$TMPDIR/.axm/cache`. 2.0 keeps them in memory only and never reads those files; you can delete that directory.
- New optional settings: `access_token` (`AXM_ACCESS_TOKEN`) to reuse one token across a run, and `max_requests_per_second` (`AXM_MAX_REQUESTS_PER_SECOND`, default 10) to cap the request rate.
- Rate limited responses (HTTP 429) are retried with backoff, honoring `Retry-After` within the operation's timeout, instead of failing when `Retry-After` exceeds 60 seconds.

The [authentication guide](../guides/authentication) covers all of it, including keeping the private key out of files and the API account role the provider needs.

## New in 2.0

Not breaking, but worth knowing about while you are editing configuration:

- Actions for one-shot operations: `axm_mdm_command_execution` (device commands), `axm_org_device_release`, `axm_webhook_ping` and `axm_webhook_redelivery`. Read the [actions guide](../guides/actions) before using the first two: they include irreversible operations.
- Data sources `axm_org_device_activation_lock_status`, `axm_mdm_command_execution` and `axm_org_device_activity`, and the fields `axm_mdm_servers` and `axm_webhook_deliveries` lacked in 1.x.
