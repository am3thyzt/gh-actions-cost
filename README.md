# gh-actions-cost

[日本語](README.ja.md)

See how many runner minutes your personal GitHub account used, which repositories drove a spike and how much Actions cost after discounts.

**Status — early development, not released yet.** The terminal UI, the local web dashboard, JSON and CSV exports and the `config` commands work.

![Terminal UI demo with sample data: pick a day with a spike, open its repositories and runner types, then compare repositories, costs and months](docs/assets/tui-en.gif)

*Recorded with sample data.*

## Usage

```sh
gh actions-cost
gh actions-cost --web
gh actions-cost --lang ja --month 2026-06
gh actions-cost --format json
gh actions-cost --month 2026-06 --format csv > usage.csv
gh actions-cost config set lang ja
gh actions-cost config set budget 25
```

Without `--format`, the terminal UI starts. Use ←/→ to switch tabs, Tab to move between panels, ↑/↓ to select, Enter for details, `[` and `]` for months and `?` for every key. Exports go to stdout and warnings to stderr. Invalid flags exit with status 2 and other errors with status 1. See the [export contract](docs/en/specification.md#export-contract).

`--web` serves the dashboard on `127.0.0.1` and opens it in your browser until you press Ctrl+C. Press `o` in the terminal UI to start it later, then `q` to quit both. `--port 9876` picks the port (the default lets the OS choose) and `--no-open` only prints the URL; `config set port` and `config set no-open true` remember them. The page has the same four views as the terminal UI, switches language without saving settings and loads nothing from the network; its assets ship in the binary.

Planned after the first release: `gh extension install am3thyzt/gh-actions-cost`.

## Reading the report

**Overview** shows metered runner minutes and net Actions cost for the UTC month; step through its chart to see each day's totals and repositories. Explore a date in **Daily**, down to the SKUs of each repository, or a project in **Repositories**. **Costs** compares daily gross and net cost, gives the discount rate and breaks the month down by billing category and SKU, including storage; select a row to see which repositories it came from. Free public runs can add minutes without adding to your bill.

Optionally run `gh actions-cost --budget 25` to compare monthly net Actions cost with a local USD target. This example uses a fictional amount. The tool works without a target and never changes GitHub budgets or stops workflows.

Use `config set lang ja` to remember Japanese or `config set budget 25` to save a local target for the active account. Flags override saved values for one run. See [local settings](docs/en/specification.md#local-settings) for storage and cleanup.

## Billing access

The prebuilt extension uses your GitHub CLI login. Run `gh auth login` if needed. If the API reports a missing OAuth `user` scope, review the permission before running `gh auth refresh -h github.com -s user`. This also grants profile write access. In testing, `read:user` revealed the plan but both billing reads still failed. See [authentication options and billing limits](docs/en/billing.md).

[Specification](docs/en/specification.md) · [Architecture](docs/en/architecture.md) · [Decisions](docs/en/decisions.md) · [Contributing](CONTRIBUTING.md) · [Security](SECURITY.md)
