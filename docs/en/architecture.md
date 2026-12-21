# Architecture

[日本語](../ja/architecture.md)

Where things live. Today only the scaffold and `internal/usage` exist; the rest of the layout below is **Planned**.

## Bird's eye view

Resolve the active account through go-gh and fetch the selected UTC month from the [personal usage report](billing.md). A complete single-page response takes two cold requests including identity. An uncached month costs one more. Filter dates, repositories and metrics locally.

```text
internal/github → monthly usage rows → internal/usage → Actions report
                                                           ├─ internal/output (JSON, CSV)
                                                           └─ TUI and web (+ optional local budget)
```

Keep snapshots in memory by host, account and UTC month. Revalidate with the stored ETag on refresh. Reuse the same snapshot on HTTP 304. Never show another account's or month's snapshot on failure. A 403 or 404 alone cannot diagnose missing permissions. Check rate limits and accepted OAuth scopes before suggesting manual reauthorization.

## Report boundaries

- Decode quantities and amounts as decimals. Parse both UTC timestamps and date-only values. Group Actions rows by UTC day, repository, SKU and unit. Count only minute units toward runner minutes and include storage in USD totals.
- Sum the returned gross, discount and net fields independently. Preserve precision through aggregation and budget comparisons. Round at display time. Keep missing values distinct from zero.
- Run the [local budget comparison](specification.md#optional-local-budget) once per report and target in Go. Both interfaces use the same result. Pass only display data to the browser. Keep targets out of the API request, cache key and exports.
- Summary can cross-check totals during investigation. The regular refresh path needs no Summary, repository metadata, Runs or Jobs requests.

## Code map

- `main.go`: calls `cmd.Execute()` and nothing else. It stays at the module root because gh-extension-precompile builds the root.
- `cmd/`: build the Cobra command tree. Validate explicit inputs before network access and pass resolved `Options` to `run`. Only account-specific settings need an identity lookup.
- `internal/config`: use `encoding/json` and `os.UserConfigDir()`. Key budgets by host and numeric user ID. Preserve other accounts on update. Treat an absent file as defaults and report invalid files without overwriting them.
- `internal/tui`: handle keyboard and resize events with Bubble Tea. Keep report calculations in `internal/usage`.
- `internal/github`: GitHub API calls through go-gh. Tests replace `api.ClientOptions.Transport` and serve files from `testdata/`.
- `internal/usage`: aggregation. Pure functions with no API or I/O dependency; table-driven tests. `Build` turns report rows into a monthly `Report` using exact decimals. `Report.Forecast` and `Report.Budget` derive the forecast and the local budget comparison without storing them in the report.
- `internal/output`: JSON / CSV writers.
- `testdata/`: sample API responses (JSON).

There is no `pkg/`: nothing here is meant to be imported by other modules.

## Conventions

- Interfaces are declared where they are used, not in `internal/github`.

## Interactive views

The command owns the report and server lifecycle. Both `internal/tui` and `internal/web` read the same snapshot. Publish a new snapshot after a successful refresh. Mark retained data stale on failure. Embed web assets and the shared `internal/i18n` JSON catalogs with `go:embed`. Keep credentials in Go. Use synthetic test fixtures only.

See the [specification](specification.md) and [decisions](decisions.md).
