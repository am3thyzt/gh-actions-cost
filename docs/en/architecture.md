# Architecture

[日本語](../ja/architecture.md)

Where things live. Today only the scaffold exists; the layout below is **Planned**.

## Bird's eye view

`gh actions-cost` fetches billing usage and workflow runs/jobs from the GitHub API, aggregates them, and prints a table, JSON or CSV (or serves a localhost dashboard).

```text
cmd (flags → Options → run)  →  internal/github (API)  →  internal/usage (aggregate)  →  internal/output (print)
```

## Code map

- `main.go`: calls `cmd.Execute()` and nothing else. It stays at the module root because gh-extension-precompile builds the root.
- `cmd/`: cobra commands (`root.go`, `usage.go`, later `serve.go`). Flags go into an `Options` struct that is passed to a `run` function, as in cli/cli. The `run` function is the use case.
- `internal/github`: GitHub API calls through go-gh. Tests replace `api.ClientOptions.Transport` and serve files from `testdata/`.
- `internal/usage`: aggregation. Pure functions with no API or I/O dependency; table-driven tests.
- `internal/output`: table / JSON / CSV writers.
- `testdata/`: sample API responses (JSON).

There is no `pkg/`: nothing here is meant to be imported by other modules.

## Conventions

- In DDD terms: `internal/usage` is the domain, `internal/github` is infrastructure, `internal/output` is presentation, and the `run` functions in `cmd/` are the use cases.
- Interfaces are declared where they are used, not in `internal/github`.
