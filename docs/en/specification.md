# Personal Actions usage

[日本語](../ja/specification.md)

All behaviors below are planned. The current build is a scaffold.

## Views

All views use the same personal Actions report for the selected UTC calendar month. Runner minutes measure metered usage across jobs, so parallel jobs can contribute more minutes than elapsed workflow time. Additional cost means net Actions usage in USD after discounts. It is provisional for the current month.

- **Overview** shows monthly runner minutes, additional cost and a month-end minutes forecast. Multiply the average across complete UTC days by the days in the month. Include confirmed zero days. Hide the forecast for closed months, gaps or no complete day.
- **Daily** switches between minutes and additional cost, daily or cumulative. Select a point or row for repository totals and shares. Leave future and missing days blank. Hide shares when the total is zero.
- **Repositories** ranks projects by the selected metric. Select a repository for its daily trend. Keep unattributed rows in totals and display them separately.
- **Costs** shows gross cost, discounts and net cost, with a breakdown by billing category (SKU). Separate runner and storage charges. Always show the costs, even without a budget.

## Optional local budget

`--budget USD` supplies a monthly comparison target for this invocation. Use the same target across views and month switches. It is independent of GitHub's budget settings, alerts and enforcement. Comparing a past month uses today's input.

| Target | Costs view |
| --- | --- |
| Omitted | Show “No local budget” and omit budget calculations. |
| Positive | Show net cost against target, percent used and remaining USD. Above target, show the excess and allow percentages above 100%. |
| Zero | Show a zero spending target and any excess. Omit the percentage. |

For example, with a fictional $25 target, $40 gross and $20 discounted, net cost is $20. Show 80% used and $5 remaining. If net cost is unknown, leave dependent values unavailable. Never infer a blocked workflow, a credit balance, remaining included minutes or a final payment from this comparison.

Budget comparisons are display-only. Reject `--budget` with `--format` to avoid silently ignoring the target. See [billing evidence](billing.md) for field definitions and limitations.

## gh actions-cost

| Flags | Behavior |
| --- | --- |
| `--tui` | Default. Start the terminal UI only. |
| `-w`, `--web` | Start the dashboard and open a browser. Add `--tui` for both. |
| `-p`, `--port` | 0 (default) lets the OS choose. Reserve 1–65535 only at server start. Report conflicts without switching ports. |
| `--no-open` | Suppress automatic browser launch. Print the URL. |
| `-l`, `--lang` | Default `en` or `ja`. Web inherits the language and offers a switch. |
| `--budget USD` | Optional nonnegative USD amount with up to two decimal places, e.g. `25.50`. Reject signs, currency symbols, exponents and grouping separators. |
| `-f`, `--format` | `json` or `csv` to stdout without UI. Reject explicit UI and server flags. |
| `-h`, `--help`, `-v`, `--version` | Print help or version without authentication. |

Reject invalid values before API access. Send errors to stderr and exit nonzero.

## Keys and server lifecycle

←/→ switch tabs, ↑/↓ select rows, Enter opens details, Esc returns. Use `[` / `]` for months, `m` for metrics, `g` for daily/cumulative, `s` to sort, `r` to refresh and `?` for help.

`o` starts the server if needed and opens its URL. Reuse the listener. Bind only to `127.0.0.1`, validate Host, deny cross-origin access and serve local assets. Shut down on `q` or Ctrl+C.
