# Copilot instructions

## Build, test, and lint
- Build: `go build -v ./...` or `make build`
- Install: `go install -v ./...` or `make install`
- Format: `gofmt -s -w -e .` or `make fmt`
- Lint: `golangci-lint run` or `make lint`
- Generate docs/code: `cd tools && go generate ./...` or `make generate`
- Unit tests: `go test -v -cover -timeout=120s -parallel=10 ./...` or `make test`
- Single test: `go test ./internal/... -run '^TestName$'`
- Acceptance tests (require AXM_* env vars): `TF_ACC=1 go test -v -cover -timeout 120m ./...` or `make testacc`

## High-level architecture
- Terraform provider built on `terraform-plugin-framework` (protocol v6) for the Apple School Manager and Apple Business API.
- **internal/provider** defines provider schema/config, registers resources/data sources/list resources, and sets up logging.
- **internal/client** implements OAuth2 JWT auth (the access token is held in memory only, nothing is written to disk) or a supplied access token, retries with backoff (429 for every method, transient server and transport errors for all but POST, honoring Retry-After within the request's deadline), a shared request rate limit, and all API calls.
- **internal/resources** contains the provider constructs: resources and list resource for MDM servers (`axm_mdm_server`), device assignments (`axm_org_device_assigned_server`), blueprints, configurations and webhooks, plus data sources named after the Apple API objects they read (`axm_mdm_server(s)`, `axm_mdm_server_devices`, `axm_mdm_device(s)`, `axm_org_device(s)`, `axm_org_device_assigned_server`, `axm_org_device_applecare_coverage`, and so on).
- **internal/common** holds shared helpers (timeouts, configure, type conversions) to be reused across resources/clients.
- **docs/** are generated from schema descriptions; **examples/** and **testing/** contain Terraform configs and manual API scripts.

## Key conventions
- Resource packages follow a consistent file split: `resource.go`, `crud.go`, `model_types.go`, `schema_types.go`, `helpers.go`, `list_resource.go`, `data_source.go` (with optional `mappings.go`, `input_builders.go`, `state_builders.go`).
- Prefer shared helpers in **internal/common** over duplicating logic in resource packages.
- Schema rule: use **sets** for user-supplied unordered collections; use **lists** for computed API data from data sources.
- Keep dependencies to native Go, `golang.org/x`, and Terraform Plugin Framework packages only.
- Code style: ensure short comments for constants, functions, variable sets, and types; avoid comments inside type definitions or function bodies.
