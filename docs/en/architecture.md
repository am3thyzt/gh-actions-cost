# Architecture

[日本語](../ja/architecture.md)

Where things live. `cmd/`, `internal/config`, `internal/github`, `internal/usage`, `internal/output`, `internal/i18n`, `internal/tui` and `internal/web` exist.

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
- `internal/tui`: the Bubble Tea model. It reads a month only through the loader that `cmd` passes in: at start, on a month change and on `r`. Tabs, metrics, sorting and drill-downs reuse the report in memory. It keeps report calculations in `internal/usage`, escapes control characters in API text and measures East Asian wide characters with its own table (ambiguous-width characters count as one column). Tests drive the model with synthetic reports and check every screen at 120×36, 80×24 and the 60×16 minimum.
- `internal/i18n`: English and Japanese catalogs as embedded JSON with named placeholders, shared with the web dashboard, plus display formatting (USD to two decimals, half up).
- `internal/web`: the loopback dashboard server (`net/http`). `Listen` binds only `127.0.0.1`; port 0 lets the OS choose and an explicit port that is taken is an error, never a silent switch. `Dashboard` opens no port until `Start`, reuses the running server and releases the port on `Close`. Every request must name the server's own `127.0.0.1:PORT` or `localhost:PORT` Host (DNS rebinding) and must not come from another site (`Origin`, `Sec-Fetch-Site`); a refresh is a `POST` that also needs the page's custom header. Responses carry a same-origin Content Security Policy and `no-store`. It serves `go:embed` assets, the `internal/i18n` catalogs and a JSON API: `/api/bootstrap`, `/api/report?month=` and `POST /api/refresh`. A report response uses the export schema plus each day's repositories, the local budget comparison computed in Go and every value the page shows, formatted in Go with the TUI's functions (USD half up to two decimals, exact minutes, shares, budget values, daily and cumulative series), so the browser never rounds numbers with floating point. The page is plain ES modules: `app.js` (state, header, status lines, tabs), `lib.js` and `ui.js` (text-only DOM helpers, tables, budget), `chart.js` and `series.js` (SVG line chart and its controls), and one module per view (`overview.js`, `daily.js`, `repos.js`, `costs.js`). It holds no cache: every read goes through the command's loader, the same one the TUI uses, so both share the client's snapshots. It writes no logs.
- `internal/github`: GitHub API calls through go-gh. `Client.Account` resolves the login once. `Client.Usage` caches snapshots in memory (15 minutes when the month was current at fetch time, 24 hours when it had closed, one minute for a partial snapshot), follows same-origin next-page links and revalidates with ETags. A later page failure, an undecodable row or a foreign next link makes the report partial with a gap code. A canceled read returns the context error and caches nothing. A numeric field that is not a JSON number is kept as an unknown value. go-gh debug logging and its disk cache stay off, so response bodies never reach logs or disk. Tests replace `api.ClientOptions.Transport` and serve files from `internal/github/testdata/`.
- `internal/usage`: aggregation. Pure functions with no API or I/O dependency; table-driven tests. `Build` turns report rows into a monthly `Report` using exact decimals. `Report.Forecast` and `Report.Budget` derive the forecast and the local budget comparison without storing them in the report.
- `internal/output`: builds one export `Document` from a report and writes it as JSON or CSV, so both formats agree.
- `testdata/` directories next to the packages hold synthetic API responses (JSON).

There is no `pkg/`: nothing here is meant to be imported by other modules.

## Conventions

- Interfaces are declared where they are used, not in `internal/github`.

## Interactive views

The command owns the report and server lifecycle. `internal/tui` and `internal/web` read the same snapshot through the client cache. Publish a new snapshot after a successful refresh. Mark retained data stale on failure. Embed web assets and the shared `internal/i18n` JSON catalogs with `go:embed`. Keep credentials in Go. Use synthetic test fixtures only.

See the [specification](specification.md) and [decisions](decisions.md).
