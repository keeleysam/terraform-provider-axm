# terraform-provider-axm

> **⚠️ This is the final release of the `neilmartin83/axm` provider.**
>
> The provider is moving to the [macadmins](https://github.com/macadmins) GitHub organisation and future releases will be published as `macadmins/axm`.
>
> **Once the new provider is available**, migrate by updating your `required_providers` block:
>
> ```terraform
> terraform {
>   required_providers {
>     axm = {
>       source = "macadmins/axm"
>     }
>   }
> }
> ```
>
> If you have existing state, migrate provider references before re-initialising:
>
> ```shell
> terraform state replace-provider neilmartin83/axm macadmins/axm
> terraform init -upgrade
> ```
>
> See [github.com/macadmins/terraform-provider-axm](https://github.com/macadmins/terraform-provider-axm) for all future releases.

Terraform Provider for the Apple School and Business Manager API

If you're new to Terraform, [check out this excellent tutorial series](https://macadminmusings.com/blog/2025/10/14/terraform-101-introduction/) by Scott Blake.

[Read the documentation to get stuck in!](https://registry.terraform.io/providers/neilmartin83/axm/latest/docs)

## Requirements

Terraform 1.14 or later. Version 2.0 relies on write-only attributes, `moved` blocks between resource types, resource identity and actions.

## Guides

* [Upgrading to 2.0](docs/guides/upgrade-to-2.0.md): every breaking change from 1.x, with `moved` and `import` blocks that carry existing MDM servers and device assignments over without sending anything to Apple.
* [Authentication](docs/guides/authentication.md): environment variables, ephemeral credentials, supplying an access token, Apple's token rate limit and the API account role the provider needs.
* [Actions](docs/guides/actions.md): device commands, device release and webhook actions, and how to keep destructive ones from running by accident.

## API Rate Limit Information

Apple does not document the API's rate limits. The provider behaves as follows:

* Requests are spread out by a shared rate limiter, 10 requests per second by default (`max_requests_per_second` or `AXM_MAX_REQUESTS_PER_SECOND`).
* Rate limited responses (HTTP 429) are retried with exponential backoff, honoring `Retry-After` as long as the wait fits in the operation's timeout. GET, PUT, PATCH and DELETE requests are also retried on transient server errors; POST requests only on 429.
* Apple's token endpoint throttles an API account after about 20 token requests in about 5 minutes, and every provider process requests its own token. The [authentication guide](docs/guides/authentication.md#apples-token-rate-limit) explains how to supply one token to a whole run instead.

Device assignment and release go through asynchronous organization device activities, and each `axm_org_device_assigned_server` submits its own, so assigning very large fleets is better done outside Terraform.

## Go Client

The provider's API client lives in [internal/client](internal/client). It is an `internal` package, so other Go modules cannot import it; it exists to serve the provider and has no stable API. The [example programs](examples/client) show how it calls the [endpoints Apple documents](https://developer.apple.com/documentation/apple-school-and-business-manager-api), and run from a checkout of this repository.
