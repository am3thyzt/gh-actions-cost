# Architecture

[日本語](../ja/architecture.md)

> **Status:** Planned. Today the repository only has the `gh extension create --precompiled=go` scaffold. This document describes the target layout.

## Layout

```text
.
├── main.go               # Calls cmd.Execute() and nothing else
├── cmd/                  # cobra commands
│   ├── root.go
│   ├── usage.go
│   └── serve.go          # Planned (later)
├── internal/
│   ├── github/           # GitHub API calls through go-gh
│   ├── usage/            # Aggregation logic (pure functions)
│   └── output/           # table / json / csv
└── testdata/             # Sample API responses (JSON)
```

There is no `pkg/` directory. Nothing in this module is meant to be imported by other modules, so everything except `main` and `cmd` lives under `internal/`.

## Packages

### `main.go` (module root)

`main.go` stays at the module root and only calls `cmd.Execute()`. `cli/gh-extension-precompile` runs `go build` at the repository root, so the `main` package must be there.

### `cmd/`

cobra commands: `root.go`, `usage.go`, and later `serve.go`. Each command follows the pattern used in `cli/cli`:

1. Flags are bound to an `Options` struct (for example `UsageOptions`).
2. `RunE` passes the struct to a `run` function (for example `runUsage(opts *UsageOptions) error`).
3. The `run` function is the use case layer: it calls `internal/github`, passes the data to `internal/usage`, and writes the result with `internal/output`.

Tests can build an `Options` value and call the `run` function directly, without parsing flags.

### `internal/github`

Calls the GitHub REST API through `github.com/cli/go-gh/v2`. It converts API responses into the types that `internal/usage` needs.

Tests replace the HTTP transport with `api.ClientOptions.Transport` and serve responses from `testdata/`, so they never reach the network.

### `internal/usage`

Aggregation logic: totals by repository, workflow, runner OS and month, cost estimates, and so on. These are pure functions with no dependency on the API or on I/O. Tests are table-driven.

### `internal/output`

Writes results as a table, JSON or CSV to an `io.Writer`.

### `testdata/`

Sample JSON responses from the GitHub API, used by tests. The `go` tool ignores directories named `testdata`.

## Mapping to DDD layers

| DDD layer | Package |
| --- | --- |
| Domain | `internal/usage` |
| Use case (application) | the `run` functions in `cmd/` |
| Infrastructure | `internal/github` |
| Presentation | `internal/output` (and cobra flag parsing in `cmd/`) |

Where this differs from a typical DDD layout, to stay idiomatic Go:

- **Interfaces are defined by the consumer.** For example, if the `run` function needs a fake API client in tests, the small interface it needs is declared next to it in `cmd/`, not in `internal/github`. `internal/github` returns concrete types.
- **No separate use case package.** The `run` function in `cmd/` is the use case. A separate `usecase/` or `application/` package would only add indirection at this size.
- **No repository or entity boilerplate.** The domain is plain structs and functions in `internal/usage`.

## References

- [github/gh-skyline](https://github.com/github/gh-skyline): `main.go` that calls `cmd.Execute()`, with `cmd/` and `internal/github`.
- [github/gh-models](https://github.com/github/gh-models): the closest example. A gh extension with cobra commands under `cmd/` and API code under `internal/`. It also has a `pkg/` directory, which this project does not use.
- [cli/cli](https://github.com/cli/cli): the `Options` struct and `run` function pattern for commands.
- [Organizing a Go module](https://go.dev/doc/modules/layout): the official guide to `cmd/` and `internal/`.

Note: gh-skyline and gh-models declare their API client interface in the client package (`internal/github`, `internal/azuremodels`). This project declares interfaces on the consumer side instead, as described above.
