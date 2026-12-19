# Personal Actions usage

[日本語](../ja/specification.md)

All behaviors below are planned. The current build is a scaffold.

## Views

- **Overview** shows monthly minutes. When verified, show allowance used / limit, percentage, remaining minutes and overage. A forecast uses the average across complete days including zero days times days in the month. Hide it until a full day is available.
- **Daily** plots daily or cumulative values by billing date. Select a point or row for repository totals and shares. Preserve gaps for missing data and future days.
- **Repositories** ranks monthly usage. Select a repository for its daily trend. Keep unattributed usage in a separate row.
- **Credits** separates USD credits applied this month, available balance, budget used / limit and charges. Each needs independent evidence. Show unavailable fields as N/A, including unsupported daily breakdowns. These sources remain under investigation.

## gh actions-cost

| Flags | Behavior |
| --- | --- |
| `--tui` | Default. Start the terminal UI only. |
| `-w`, `--web` | Start the dashboard and open a browser. Add `--tui` for both. |
| `-p`, `--port` | 0 (default) lets the OS choose. Reserve 1–65535 only at server start. Report conflicts without switching ports. |
| `--no-open` | Suppress automatic browser launch. Print the URL. |
| `-l`, `--lang` | Default `en` or `ja`. Web inherits the language and offers a switch. |
| `-f`, `--format` | `json` or `csv` to stdout without UI. Reject explicit UI and server flags. |
| `-h`, `--help`, `-v`, `--version` | Print help or version without authentication. |

Reject invalid values before API access. Send errors to stderr and exit nonzero.

## Keys and server lifecycle

←/→ switch tabs, ↑/↓ select rows, Enter opens details, Esc returns. Use `[` / `]` for months, `m` for metrics, `g` for daily/cumulative, `s` to sort, `r` to refresh and `?` for help.

`o` starts the server if needed and opens its URL. Reuse the listener. Bind only to `127.0.0.1`, validate Host, deny cross-origin access and serve local assets. Shut down on `q` or Ctrl+C.
