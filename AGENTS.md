# AGENTS.md — terraform-provider-axm

A Terraform provider for the Apple School & Business Manager API, built on
`terraform-plugin-framework` (protocol v6).

## Key commands

| Action | Command |
|--------|---------|
| Build | `go build -v ./...` |
| Format | `gofmt -s -w -e .` |
| Lint | `golangci-lint run` |
| Generate docs | `cd tools && go generate ./...` (requires Terraform installed) |
| Unit tests | `go test -v -cover -timeout=120s -parallel=10 ./...` |
| Single unit test | `go test ./internal/... -run '^TestName$'` |
| Acceptance tests | `TF_ACC=1 go test -v -cover -timeout=120m ./...` |
| Install | `go install -v ./...` |
| Full CI check | `make fmt lint generate` then unit tests (generated docs must be committed) |

## Architecture

- **`main.go`** — entrypoint; serves `provider.NewProtocol6` with `tf6server.Serve` at `registry.terraform.io/neilmartin83/axm`. `NewProtocol6` is the framework's protocol 6 server plus a workaround for terraform-plugin-framework issue 1334 (write-only action attributes always fail validation); `acctest` serves the same factory. Remove the workaround once the framework is fixed.
- **`internal/provider/`** — provider schema, env-var config, registers all resources/data sources/list resources
- **`internal/client/`** — OAuth2 JWT client (access token held in memory only, nothing written to disk), rate-limit retry, all API calls
- **`cmd/axm-token/`**: fetches one access token with the `AXM_*` key credentials and prints it for `AXM_ACCESS_TOKEN`; built with `go build ./cmd/axm-token`, not part of the release artifacts (keep it out of `.goreleaser.yml`)
- **`internal/resources/`** — one package per resource type with standard files: `resource.go`, `crud.go`, `model_types.go`, `schema_types.go`, `data_source.go`, `list_resource.go` (and `_test.go` variants)
- **`internal/actions/`**: one package per action (`action.go`, `action_test.go`), each implementing `action.ActionWithConfigure`; registered in `Actions()` in `internal/provider/provider.go`, examples in `examples/actions/<type>/action.tf`
- **`internal/common/`** — shared helpers: `configure.go` (client extraction), `filters.go`, `scope.go`, `sets.go`, `timeouts.go`, `type_conversions.go`
- **`tools/tools.go`** — generates docs (`tfplugindocs`) and copyright headers (`copywrite`)

## Provider auth

Configurable via provider block attributes or env vars:
`AXM_TEAM_ID`, `AXM_CLIENT_ID`, `AXM_KEY_ID`, `AXM_PRIVATE_KEY`, `AXM_SCOPE`, `AXM_MAX_REQUESTS_PER_SECOND`, `AXM_ACCESS_TOKEN`
(`scope` defaults to `business.api`; valid: `business.api`, `school.api`)

Either `access_token` / `AXM_ACCESS_TOKEN` or all of `client_id`, `key_id` and `private_key` must be set. A supplied access token is used as the bearer token with no token request (`client.ClientOptions.AccessToken`, `suppliedTokenSource`). On a 401 it is discarded: with complete key credentials the client fetches its own token once and uses that from then on; without them requests fail with "The supplied access token ... was rejected by Apple". Fake: `IssueToken()` registers a token the fake accepts without a token request.

For tests only (not user-facing): `AXM_API_BASE_URL` overrides the scope's API base URL and `AXM_TOKEN_URL` overrides Apple's OAuth token endpoint, so the provider can run against a local fake.

## API rate limits & retry

- GET: ~20 req/min, POST: ~10 req/hr (undocumented by Apple)
- One rate limiter per client, shared by all requests: `max_requests_per_second` / `AXM_MAX_REQUESTS_PER_SECOND`, default 10 (burst 10, starting empty). Token requests bypass it.
- GET, PUT, PATCH and DELETE retry on 429, 500, 502, 503, 504 and transport errors; POST retries only on 429. Up to 5 retries.
- Backoff is 2s doubling to 30s with ±20% jitter. On 429, `Retry-After` is honored unless it would pass the request context's deadline, in which case the error is returned at once.
- Token endpoint: Apple returns 429 `{"error":"invalid_request","error_description":"Too many requests"}` after about 20 tokens in 5 minutes per API account (in testing the throttle lasted more than an hour: still in force after 73 minutes, cleared within about 3.5 hours), and every provider process fetches its own token. The token fetch retries 429 only, up to 5 times with the same backoff (±20% jitter) and `Retry-After`, never past the context deadline, with a 5 minute ceiling when there is none, and then fails with a message explaining the throttle. Retries happen inside the single-flight fetch. Fake: `ThrottleTokens(n, retryAfter)` and `TokenRequests()`.
- A 401 drops the cached access token and retries once with a fresh one.
- Non-2xx responses become `*client.APIError`; check 404 and 409 with `client.IsNotFound` / `client.IsConflict`, never by matching error strings.

## Testing

- Unit tests run in CI on every PR/push to main.
- Acceptance tests require live API credentials (`AXM_*` env vars) and are **manual only** (`workflow_dispatch`). Never run `make testacc` without credentials.
- Acceptance runs on Terraform `1.14.*` with `-count=1 -p=1` (no cache, serial).
- Test fixtures and manual config live in `testing/` (gitignored).
- Provider tests use `acctest.ProviderFactories`. Fake-backed tests start `fakeapple.New(t)`, call `acctest.UseFake(t, s)` and run with `resource.UnitTest`; live acceptance tests call `acctest.PreCheck(t)`. `internal/fakeapple` is an in-memory fake of the Apple API that reproduces live-verified behaviors; extend it in the same commit as each new endpoint. Action tests run the action through Terraform with `resource.UnitTest` and a `terraform_data` resource whose `action_trigger` fires it on create (terraform-plugin-testing has no `-invoke` step); `acctest.InvokeAction` covers `terraform apply -invoke` itself.

## Conventional commits & release

- Release-please scans commits on `main` for conventional-commit messages and opens Release PRs.
- Merging a Release PR creates a GitHub release + `v*` tag.
- GoReleaser builds multi-platform binaries on tag push (`goreleaser release --clean`).

## Style conventions

- Resource packages: **sets** for user-supplied unordered collections; **lists** for computed API data from data sources.
- Copyright header: `// Copyright Neil Martin 2026\n// SPDX-License-Identifier: MPL-2.0`
- Dependencies: native Go, `golang.org/x/*`, and Terraform Plugin Framework only.
- Comments on constants/functions/types are OK; avoid comments inside type definitions or function bodies.
