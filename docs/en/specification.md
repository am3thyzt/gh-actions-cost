# Personal Actions usage

[日本語](../ja/specification.md)

Local settings, the flags, JSON/CSV exports, the terminal UI and the web dashboard are implemented.

## Views

All views use the same personal Actions report for the selected UTC calendar month. Runner minutes measure metered usage across jobs, so parallel jobs can contribute more minutes than elapsed workflow time. Additional cost means net Actions usage in USD after discounts. It is provisional for the current month.

- **Overview** shows monthly runner minutes, net cost, the month-end minutes forecast and, when configured, local budget progress, with the top repositories beside them. A full-width chart follows, then the selected day: its date and weekday, runner minutes and net cost with their month-to-date totals, gross cost and discounts, the number of repositories, and, when there is room, the change from the previous day and the share of the month in the active metric. Its repositories with their shares sit beside it on wide terminals and below it on narrow ones. Ratios without a defined base, such as a share of zero or a change from the previous month, are left out.
- **Daily** switches between minutes and additional cost, daily or cumulative. Its list gives each date with its weekday, the day's minutes and net cost and, when they fit, the month-to-date minutes and net cost, always summed in date order whatever the sort. A wide terminal shows the selected day's summary, as on Overview, beside the list. Select a point or row and press Enter for the day's details: the day against the month to date, repository totals and shares, and the selected repository's SKUs. Leave future days blank. Hide shares when the total is zero.
- **Repositories** ranks projects by the selected metric. Select a repository for its daily trend. Keep unattributed rows in totals and display them separately.
- **Costs** shows gross cost, discounts and net cost, with a breakdown by billing category (SKU). Separate runner and storage charges. Always show the costs, even without a budget.

Display USD to two decimal places in both languages. Round half up only for display. Use the original precision for comparisons and exports. In Costs, press `b` or follow the web link to GitHub Billing to check the shared allowance. The net cost measures additional Actions usage. It cannot identify credits consumed.

## Provisional and incomplete data

- Include today's provisional UTC usage in totals and charts. For the current month, add the average minutes per completed UTC day times the days strictly after today to the total so far. Hide the forecast until one day has ended and for closed months.
- Count days without rows in a successful report as zero for calculations. Preserve the distinction from measured zeros. For a known partial failure, count missing contributions as zero, flag affected totals and warn that usage and budget consumption may be understated.
- On a failed monthly read, show a stale snapshot for the same host, account and month if available. Otherwise show an error. Never substitute an empty month.

## Optional local budget

`--budget USD` supplies a monthly comparison target for this invocation. Use the same target across views and month switches. It is independent of GitHub's budget settings, alerts and enforcement. Comparing a past month uses today's input.

| Target | Costs view |
| --- | --- |
| No saved or explicit target | Show “No local budget” and omit budget calculations. |
| Positive | Show net cost against target, percent used and remaining USD. Above target, show the excess and allow percentages above 100%. |
| Zero | Show a zero spending target and any excess. Omit the percentage. |

For example, with a fictional $25 target, $40 gross and $20 discounted, net cost is $20. Show 80% used and $5 remaining. If net cost is unknown, leave dependent values unavailable. Never infer a blocked workflow, a credit balance, remaining included minutes or a final payment from this comparison.

Budget comparisons are display-only. Reject `--budget` with `--format` to avoid silently ignoring the target. See [billing evidence](billing.md) for field definitions and limitations.

## gh actions-cost

| Flags | Behavior |
| --- | --- |
| `--tui` | Default. Start the terminal UI only. |
| `-w`, `--web` | Start the dashboard, print `Dashboard: URL` to stdout and open a browser. Alone it serves until Ctrl+C and needs no terminal. Add `--tui` for both; quitting the TUI stops the server. |
| `-p`, `--port` | Applies to `--web` and to a dashboard started later with `o`. 0 (default) lets the OS choose. Reserve 1–65535 only at server start. Report conflicts without switching ports. |
| `--no-open` | Suppress automatic browser launch when the dashboard starts. Print the URL (with `o`, show it in the status line). |
| `-l`, `--lang` | Default `en` or `ja`. Web inherits the language and offers a switch. |
| `-m`, `--month YYYY-MM` | Default to the current UTC month. Reject invalid or future months. Applies to views and exports. |
| `--budget USD` | Optional nonnegative USD amount with up to two decimal places, e.g. `25.50`. Reject signs, currency symbols, exponents and grouping separators. |
| `-f`, `--format` | `json` or `csv` to stdout without UI. Reject explicit UI, server, budget and language flags. |
| `-h`, `--help`, `-v`, `--version` | Print help or version without authentication. |

Reject invalid values before API access. Send errors to stderr and exit nonzero: 2 for invalid flags, arguments or values, 1 for other failures. A partial export still exits 0 with warnings on stderr.

## Local settings

Run `gh actions-cost config` with one of the following commands. KEY is `lang`, `port`, `no-open` or `budget`. Language, port and no-open are global. A budget belongs to the active host and numeric GitHub user ID.

| Command | Effect |
| --- | --- |
| `set lang ja`, `set budget 25` | Save one value using the corresponding flag's validation rules. |
| `set port 9876`, `set no-open true` | Save the dashboard port (0–65535, 0 lets the OS choose) or whether to print its URL instead of opening a browser (`true` or `false`). |
| `get KEY`, `list` | Inspect one setting or the saved global settings and current account's budget. |
| `unset KEY` | Remove a saved global setting or the active account's budget. |
| `path` | Print the configuration path. |
| `reset` | Clear all saved settings, including other accounts' targets. |

Explicit flags override saved settings for one invocation, including `--budget 0`, `--port 0` and `--no-open=false`. Defaults are English, port 0, opening a browser and no target. Exports ignore saved budgets. An explicit `--budget` still conflicts with `--format`.

Only explicit configuration changes write to `gh-actions-cost/config.json` under the OS user configuration directory. Installation, normal use and web language changes create no file. Keep this versioned file separate from GitHub CLI settings. Never store credentials or usage reports. To remove settings before uninstalling, run `gh actions-cost config reset`.

## Export contract

JSON separates `meta` (schemaVersion, generatedAt, timezone, currency, period, status, warnings) from `result` (summary, daily, repositories, skus). Version the schema independently of the CLI. Keep keys language-independent. Use `partial` and a warning code for partial failures. Keep unknown source values null even when totals use a zero fallback. CSV and JSON preserve numeric precision without display symbols. Send diagnostics to stderr.

Schema version 1 adds a `categories` split (runner, storage, other) and a month-end `forecast` to the summary. Every total carries `rows` and `incomplete`. Future days and unknown totals are null, and unattributed usage has a null repository name. CSV is one table built from the same data: a `record` column (`summary`, `category`, `forecast`, `day`, `repository`, `sku`), the period, then the same values with unknown cells empty. Repository, SKU and unit labels in CSV are neutralized against spreadsheet formulas and control characters.

## Keys and server lifecycle

←/→ or `h`/`l` switch tabs and 1–4 jump to one. Tab and Shift+Tab move the focus, forward and backward with wraparound, between the panels of a view that have a selection or rows to scroll. Summaries and empty, hidden or fully visible scroll-only panels are skipped, and a chart and the list that share its selected day are one stop. ↑/↓ or `j`/`k` move the selection of the focused panel, or scroll it when it has no selection: the Costs breakdown opens nothing, so it only scrolls. A day's repositories open nothing either, but keep a selection marked `•`. Overview cycles its chart, the selected day's repositories and the top repositories. On its chart `j`/↓ selects the next day and `k`/↑ the previous one in date order, PgDn/PgUp move by a week and Home/End go to the first day and to the latest day that has started; days that have not started are never selected, and a future day chosen in Daily moves to the latest started day on Overview. Overview and Daily share the selected day, and the chart marker, the day summary and the day's repositories change together. Ctrl+D/Ctrl+U move by half a page, PgDn/PgUp (and Space) by a page and Home/End to the first or last row. Only the focused panel moves. Enter opens the details of a row marked `›`, and Esc returns to the same row, scroll position and focus. On Overview, Enter on the chart opens the selected day's repositories, Enter on one of the day's repositories opens the same view with that repository selected, and Enter on a top repository opens its daily trend at the selected day; these details stay on the Overview tab. A day's details, from Overview or Daily, compare the day with the month to date through it, both in UTC days: a row for the day, labeled with its date and weekday, and a row for the month to date give runner minutes, net cost, gross cost and discounts, below a line with the day's state and number of repositories, so a terminal too short for the Overview day summary still shows them. The day's repositories follow with their minutes, net cost and share of the active metric, and usage without a repository keeps its own row. The selected repository, marked `•`, has its SKUs in a box beside or below: each SKU with its quantity in its own unit, so storage is never added to minutes, and its gross cost, discounts and net cost. The box changes as the selection moves, and when it is clipped it is a focus stop that scrolls. Without the month-to-date columns, which Daily leaves out when they do not fit, cumulative mode shows running totals in the list as it does in the chart. Switching tabs keeps each tab's selection, scroll position and focus, and switching the metric or refreshing keeps the selected day and repository, falling back to the same row number when one is gone. Use `[` / `]` for months, `m` for metrics, `g` for daily/cumulative, `s` to sort, `r` to refresh and `?` for help. `b` opens GitHub Billing from any tab after releasing the terminal, so the browser launcher cannot draw over the UI.

The terminal UI needs an interactive terminal; otherwise it exits 1 and suggests `--format`. Below 60×12 it shows only a centered request for a larger window. Charts draw daily values as bars of eighth blocks and cumulative values as a connected line of Braille dots, with the days of the month spread across the plot width. A value axis starts at zero and ends at a round upper bound, with ticks in minutes (`min`/`分`) or in dollars to the cent; steps are 1, 2, 2.5 or 5 times a power of ten and never finer than a minute or a cent, so rounded labels never repeat. Day numbers label the first and last day and every day, second, fifth or tenth day that fits without touching another label. Charts leave days that have not started blank and mark a day without rows `·`, a measured zero `_` and an unknown value `?`: on the bottom row under bars, where an unknown day never gets a bar even if some of its rows had values, and on the axis line under a line, so the markers never cut it. The line stops at an unknown value rather than draw through it. The provisional current day is marked `~` on the axis line, or on the date line in a chart too short for an axis line. The selected day has a caret `▲` under it and, on a line, a dot `●`, in the accent color, and the chart title gives its exact value; a long repository name in the title is shortened first so the value stays visible. When the value axis would leave less than a column per day, the chart leaves it out and shows the largest value in the title instead. Sorting a list never reorders a chart. Every state also has a text marker: `›` for a selected row that Enter opens, `•` for a selected row that opens nothing, a heavy border for the focused panel, the visible range (such as `1–12 of 31`) on the bottom border of a clipped list, brackets for the active tab, `!` for warnings and `!!` for errors. The key line lists only the keys that apply to the view and its focused panel and, when it is too narrow, drops other actions before tabs and before the keys that move, open and go back; the help lists every key.

The layout follows the terminal's columns and rows independently. The header, the status line and the key line always stay. Narrow terminals stack panels in one column. From 100 columns Overview puts the monthly summary beside the top repositories and the day summary beside the day's repositories; from 120 columns a short window (body under 18 rows) puts the Daily and repository-trend charts beside their lists; from 150 columns Costs puts the summary beside the breakdown. From 120 columns, when the SKUs fit beside them with every quantity and every SKU name of up to 24 columns whole, a day's details put the comparison above the repositories in a left column and the SKUs beside them; narrower terminals stack them, and short ones put the comparison inside the repositories box, dropping its state line and then the month to date, so a row of SKUs stays on screen down to 60×12 when no warning takes a line. The Daily list adds the weekday and the month-to-date columns, then the month-to-date columns, then the weekday, as width allows while keeping room for notes, and shows the selected day's summary beside it when at least 46 columns remain. Extra rows go to charts and to visible list rows, so tall terminals show the whole month. Tables take only the rows they need, and name columns are only as wide as the longest name, so amounts stay next to their labels. Terminals under 20 rows fold warnings into one line. Overview keeps the monthly summary, the top repositories and the chart; as rows run short it shortens the ranking, folds the day summary into three lines, then leaves the day panels out, in which case Enter on the chart shows the day, and its panels keep their size while the selection moves. When rows run short, Overview drops the forecast, then the budget, and always keeps minutes and net cost; Costs leaves out its notes, then the budget bar, then puts gross, discounts and net cost on one line and drops the budget, so the breakdown and its first rows stay on screen down to the 60×12 minimum. The help lists those notes too and scrolls with ↑/↓ when it does not fit. Narrow tables shrink amount columns rather than cut the net cost, and give names and quantities the rest: when both do not fit, each item and SKU name keeps 15 characters after its indent and each quantity its number, and a unit is shortened before a name. A resize keeps the selection and clamps scrolling.

The default TUI opens no port. The first `o` starts the server, later presses reuse it, and the browser opens after the TUI releases the terminal; with `--no-open` the status line shows the URL. A failed start, such as a taken port, opens nothing and can be retried. The server binds only to `127.0.0.1`, accepts only its own `127.0.0.1:PORT` or `localhost:PORT` Host, denies cross-origin requests and serves only embedded assets: no CDN, external fonts or Node.js. It shuts down and releases the port on `q`, Ctrl+C or, with `--web` alone, an interrupt.

The web dashboard has the same Overview, Daily, Repositories and Costs views. The header moves between UTC months (later months are disabled), refreshes with the last read time and switches language without saving settings. Only a month change or Refresh reads GitHub; tabs, metrics, the daily/cumulative mode, sorting and selections do not. Charts are SVG with axis units, leave days that have not started blank and show each day's exact value on hover, tap or keyboard focus (←/→, Home/End, Enter to select, Esc to clear); a date table and a table of values give the same data as text. Repositories sorts by name, minutes, net cost or share, keeps unattributed usage last and opens a repository's daily trend. Costs caps only the budget bar at 100% and links to GitHub Billing. Loading, empty, provisional, partial, stale and failed reads are stated in words, with Try again for failures. Every value is formatted by the server like the TUI and inserted as text.
