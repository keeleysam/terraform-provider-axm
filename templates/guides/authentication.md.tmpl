---
page_title: "Authentication and Configuration"
subcategory: ""
description: |-
  How to create an API account for the axm provider, pass its credentials without writing them to disk, choose the scope, check the setup, and deal with Apple's token rate limit and role errors.
---

# Authentication and Configuration

The provider authenticates as an API account created in Apple Business or Apple School Manager. It needs the account's client ID, a key ID, the private key and the API scope.

## Creating an API account

1. Sign in to Apple Business as an Organization Administrator (in Apple School Manager, an Administrator) and open Preferences, then API. See [Apple's guide to API accounts](https://support.apple.com/guide/business/axm33189f66a).
2. Create an account and give it a role. A new account gets the built-in IT Administrator role, which covered everything tried with the provider in testing; a narrower custom role is described under [The API account's role](#the-api-accounts-role).
3. Generate a key and download the private key file (`.pem`). Apple lets you download it only once, so put it straight into your secrets manager.
4. Note the client ID (it starts with `BUSINESSAPI.` or `SCHOOLAPI.`) and the key ID.

## Which scope to use

Use `scope = "business.api"` (the default) for an Apple Business account and `scope = "school.api"` for an Apple School Manager account; the client ID prefix tells you which one you have.

Most of the provider needs `business.api`. With `school.api` the provider refuses, at plan time, the following, and each of their pages says so:

| Kind | Not available with `school.api` |
|---|---|
| Resources | creating, changing or deleting `axm_mdm_server`; `axm_blueprint`, `axm_configuration`, `axm_webhook` |
| Actions | all four |
| Data sources | apps, packages, users, user groups, organizational units, audit events, blueprints, configurations, webhooks, webhook deliveries, `axm_mdm_command_execution` |
| List resources | `axm_blueprint`, `axm_configuration`, `axm_webhook` |

The device data sources (`axm_org_device*`, `axm_mdm_device*`), the MDM server data sources, `axm_org_device_assigned_server` (resource and data source) and the `axm_mdm_server` list resource are not refused.

## Settings and environment variables

Every setting can come from the provider block or from an environment variable. A value in the provider block wins over the environment variable.

| Provider setting | Environment variable | Notes |
|---|---|---|
| `client_id` | `AXM_CLIENT_ID` | The API account's client ID, such as `BUSINESSAPI.abcdef12-...`. |
| `key_id` | `AXM_KEY_ID` | The ID of the API account's key. |
| `private_key` | `AXM_PRIVATE_KEY` | The contents of the `.pem` file, not its path. Sensitive. |
| `team_id` | `AXM_TEAM_ID` | Defaults to the client ID, which is what Apple expects. |
| `scope` | `AXM_SCOPE` | `business.api` (the default) or `school.api`, see [Which scope to use](#which-scope-to-use). |
| `access_token` | `AXM_ACCESS_TOKEN` | Optional: a token fetched earlier for the same API account, see [Supplying an access token](#supplying-an-access-token). Sensitive. |
| `max_requests_per_second` | `AXM_MAX_REQUESTS_PER_SECOND` | Optional cap on API requests per second, shared by all of Terraform's parallel operations. Defaults to 10. |

Either `access_token` or all of `client_id`, `key_id` and `private_key` must be set.

## Passing the credentials

### Environment variables

With every value in the environment, the provider block can be empty:

```terraform
provider "axm" {}
```

```shell
export AXM_CLIENT_ID="BUSINESSAPI.abcdef12-3456-4789-abcd-ef1234567890"
export AXM_KEY_ID="98765432-dcba-4321-9876-543210fedcba"
export AXM_PRIVATE_KEY="$(op read 'op://IT/Apple Business API/private_key')"
export AXM_SCOPE="business.api"
```

The example reads the key from 1Password's CLI; any secrets tool that prints the key works the same way. In CI, set the variables from the pipeline's secret store.

### A key file

`private_key` takes the key's contents, so a key file is read with `file()`. Keep the file outside the repository; the value is marked sensitive, so plans do not show it.

```terraform
provider "axm" {
  client_id   = "BUSINESSAPI.abcdef12-3456-4789-abcd-ef1234567890"
  key_id      = "98765432-dcba-4321-9876-543210fedcba"
  private_key = file(pathexpand("~/.config/axm/private_key.pem"))
}
```

### Ephemeral values

Provider blocks accept ephemeral values, so the credentials can come straight from an ephemeral resource. Terraform then never stores them in state or in plan files. This example reads a JSON secret with `client_id`, `key_id` and `private_key` keys from AWS Secrets Manager; it needs a version of the AWS provider that has the `aws_secretsmanager_secret_version` ephemeral resource, with its own credentials configured as usual:

```terraform
terraform {
  required_providers {
    aws = {
      source = "hashicorp/aws"
    }
  }
}

provider "aws" {
  region = "us-east-1"
}

ephemeral "aws_secretsmanager_secret_version" "axm" {
  secret_id = "apple-business-api"
}

locals {
  axm_credentials = jsondecode(ephemeral.aws_secretsmanager_secret_version.axm.secret_string)
}

provider "axm" {
  client_id   = local.axm_credentials.client_id
  key_id      = local.axm_credentials.key_id
  private_key = local.axm_credentials.private_key
  scope       = "business.api"
}
```

The same pattern works with any provider that offers an ephemeral resource for secrets, and with an ephemeral input variable (`variable "axm_private_key" { ephemeral = true }`).

## Checking the setup

This configuration reads the organization's MDM servers, which works with either scope and with the smallest role below:

```terraform
data "axm_mdm_servers" "all" {}

output "mdm_server_names" {
  value = [for server in data.axm_mdm_servers.all.servers : server.server_name]
}
```

`terraform plan` should list the server names under "Changes to Outputs". If it fails instead, see [Troubleshooting](#troubleshooting).

## How the provider gets a token

1. For each token request the provider signs a fresh client assertion with the private key. The assertion is valid for 5 minutes, because it is only used to request a token.
2. It sends the assertion to Apple's token endpoint.
3. Apple returns an access token that lasts one hour. Each provider process holds it in memory, shares it between all its resources and data sources, and requests a new one within 5 minutes of expiry.
4. Every API call carries the access token.

Also:

- **Nothing is written to disk.** 1.x cached the assertion and token in files under `$TMPDIR/.axm/cache`; 2.0 never reads or writes them, and that directory can be deleted.
- The provider redacts the `Authorization` header, assertions, tokens, the private key, passwords, passcodes and signed download URLs from its logs, including with `TF_LOG=DEBUG`.
- Secrets inside resources and actions, and the MDM server certificate, are write-only and never stored in state: the certificate (`server_certificate_wo`, write-only because sending it again resets the server's ADE token), the webhook secret (`secret_wo`) and the passwords of `axm_mdm_command_execution`.

## Apple's token rate limit

Apple's token endpoint throttles each API account separately, and Apple documents no numbers. In testing, about 20 token requests in about 5 minutes on one API account were followed by HTTP 429 `Too many requests` for more than an hour: the throttle was still in force after 73 minutes and had cleared within about 3.5 hours. A different API account in the same organization still got tokens, and the API itself (as opposed to the token endpoint) never answered 429.

Every provider process requests its own token, and Terraform starts a provider process for each command, sometimes more than one. A dozen or so `terraform plan` and `apply` runs in quick succession against one API account can therefore hit the limit. When the token endpoint answers 429, the provider retries with backoff (honoring `Retry-After`) and, if it is still refused, fails with an error saying that Apple's token endpoint is rate limiting the account.

Normal use, a few plans and applies at a time, stays well below the limit. For tight loops (developing a configuration, test suites, many workspaces in one pipeline), supply one token to the whole run.

If an account is already throttled:

- wait, which can take hours;
- or, if you still have a token fetched earlier for that account that has not expired, supply it with `AXM_ACCESS_TOKEN`: the throttle is on the token endpoint, so a token Apple already issued should keep working until it expires;
- or use another API account in the same organization.

A separate API account for CI keeps a throttled pipeline from blocking interactive work, and the other way round.

## Supplying an access token

When `access_token` or `AXM_ACCESS_TOKEN` is set, every provider process uses that token and requests none of its own. `client_id`, `key_id` and `private_key` then become optional. If they are also set and Apple rejects the supplied token with a 401 (for example because it has expired after its hour), the provider discards it and fetches its own token once. Without them, the request fails with an error saying the supplied token was rejected.

The provider's source repository includes `axm-token`, a small command that fetches one token with the same `AXM_*` key credentials and prints only the token. It is not part of the release downloads, so build it from the source with Go (the version named in `go.mod`; Go 1.21 and later download it automatically). Use the tag of the release you run; GitHub redirects the address below if the repository moves:

```shell
git clone --depth 1 --branch v2.0.0 https://github.com/neilmartin83/terraform-provider-axm.git
cd terraform-provider-axm
go build -o axm-token ./cmd/axm-token
```

`go run` or `go install` with `@v2.0.0` does not work: the provider's Go module path has no `/v2` suffix, so Go refuses its 2.x tags. Then:

```shell
export AXM_CLIENT_ID="BUSINESSAPI.abcdef12-3456-4789-abcd-ef1234567890"
export AXM_KEY_ID="98765432-dcba-4321-9876-543210fedcba"
export AXM_PRIVATE_KEY="$(op read 'op://IT/Apple Business API/private_key')"

export AXM_ACCESS_TOKEN="$(./axm-token)"

terraform plan
terraform apply
```

`axm-token` also reads `AXM_TEAM_ID` and `AXM_SCOPE`, writes no files, retries while the token endpoint is throttling, and prints errors to stderr only. In CI, fetch the token in one step and pass it to the later steps as a masked secret. The token grants the API account's access for an hour, so treat it like the private key. Without Go, any tool that can sign an ES256 JSON web token can fetch a token; Apple's [Implementing OAuth for the Apple School Manager and Apple Business API](https://developer.apple.com/documentation/apple-school-and-business-manager-api/implementing-oauth-for-the-apple-school-manager-and-apple-business-api) shows the steps with a Python example.

## The API account's role

An API account can be given a custom role instead of a built-in one. The privilege names below are as Apple Business shows them, and the results were tested against Apple Business only. Roles are described in [Apple's guide to API accounts](https://support.apple.com/guide/business/axm33189f66a).

| What you use | Privileges | Tested |
|---|---|---|
| `axm_mdm_server` and the MDM server data sources | **View, add, and delete device management services** (see below) | Yes, whole lifecycle |
| `axm_org_device`, `axm_org_devices`, `axm_org_device_activation_lock_status`, `axm_mdm_device`, `axm_mdm_devices` | Readable with the role above | Yes |
| Organizational unit data sources | **View organizational units** | Yes |
| User and user group data sources | **View users** and **View user groups** | Yes |
| `axm_org_device_assigned_server`, `axm_org_device_release` | Not covered by the privileges above (assignment was refused with HTTP 403); the privilege needed was not identified | No |
| Apps, packages, blueprints, configurations, webhooks, audit events | Not covered by the privileges above (refused with HTTP 403); not identified | No |
| Device commands (`axm_mdm_command_execution`), AppleCare coverage (`axm_org_device_applecare_coverage`) | Not tried with the role above | No |

What was tried with a custom role holding the privileges above: reading MDM servers, organization devices, devices on built-in management, activation lock status, organizational units, users and user groups worked, and so did creating, changing and deleting an MDM server; reading apps, packages, audit events, blueprints, webhooks and configurations was refused with HTTP 403, and so was assigning a device to a server. Device commands and AppleCare coverage were not tried, so whether the role allows them is unknown.

**View, add, and delete device management services** also covers editing a server despite its wording: renaming it, sending its certificate, and changing `enable_mdm_disown_flag` and `default_product_families`. Apple Business adds **View device management services and add devices with Apple Configurator** automatically with it and does not let you clear it; that privilege adds nothing the provider uses.

Actions need a role that allows the operation as well: `axm_org_device_release` uses the same organization device activities as assignment, which the role above was refused, so it is very likely refused too (not attempted, since a release cannot be undone).

The built-in IT Administrator role covers all of it but is broader than the provider needs. No read-only role was found: in testing, MDM server visibility came only with the "View, add, and delete device management services" privilege, so use the same role for plan and apply.

## Troubleshooting

| Error | Cause and fix |
|---|---|
| `Missing Credentials` | Neither `access_token` nor all of `client_id`, `key_id` and `private_key` are set in the provider block or the environment. The message lists what is missing. |
| The token request is refused with HTTP 400 or 401 (`invalid_client`) | Check the client ID and key ID, that `private_key` holds the whole `.pem` file including its `BEGIN` and `END` lines, that the key has not been revoked, and that `scope` matches the account (`BUSINESSAPI.` or `SCHOOLAPI.`). |
| `Unsupported Scope` (`... is only available when scope is set to "business.api".`) | The construct needs an Apple Business account, see [Which scope to use](#which-scope-to-use). |
| HTTP 403 `FORBIDDEN_ERROR`, "The API key in use does not allow this request" | The account's role lacks a privilege the request needs, see [The API account's role](#the-api-accounts-role). |
| "Apple's token endpoint is rate limiting this API account" | See [Apple's token rate limit](#apples-token-rate-limit). |
| "The supplied access token ... was rejected by Apple" | The token in `access_token` has expired (tokens last one hour) or belongs to another account. Fetch a new one, or also set the key credentials so the provider can fetch its own. |
