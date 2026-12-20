# Architecture

[日本語](../ja/architecture.md)

Where things live. Today only the scaffold exists; the layout below is **Planned**.

## Bird's eye view

The planned CLI reads billing data once per refresh and shares one monthly report across views. Workflow attribution is deferred.

```text
cmd (flags → Options → run)  →  internal/github (API)  →  internal/usage (aggregate)  →  internal/output (print)
```

## Code map

- `main.go`: calls `cmd.Execute()` and nothing else. It stays at the module root because gh-extension-precompile builds the root.
- `cmd/`: parse standard Go `flag` options, validate them and pass `Options` to `run`.
- `internal/github`: GitHub API calls through go-gh. Tests replace `api.ClientOptions.Transport` and serve files from `testdata/`.
- `internal/usage`: aggregation. Pure functions with no API or I/O dependency; table-driven tests.
- `internal/output`: JSON / CSV writers.
- `testdata/`: sample API responses (JSON).

There is no `pkg/`: nothing here is meant to be imported by other modules.

## Conventions

- Interfaces are declared where they are used, not in `internal/github`.

## Interactive views

The command owns the report and server lifecycle. Both `internal/tui` and `internal/web` read the same snapshot. Publish a new snapshot after a successful refresh. Mark retained data stale on failure. Embed web assets and the shared `internal/i18n` JSON catalogs with `go:embed`. Keep credentials in Go. Use synthetic test fixtures only.

See the [specification](specification.md) and [decisions](decisions.md).
