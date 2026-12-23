# gh-actions-cost

[日本語](README.ja.md)

See how many runner minutes your personal GitHub account used, which repositories drove a spike and how much Actions cost after discounts.

It has a terminal UI, a local web dashboard and JSON and CSV exports, in English and Japanese. Until 1.0, a minor release may change flags or output.

![Terminal UI demo with sample data: pick a day with a spike, open its repositories and runner types, then compare repositories, costs and months](docs/assets/tui-en.gif)

*Recorded with sample data.*

## Install

You need the [GitHub CLI](https://cli.github.com/) (`gh`) and a personal GitHub account. Prebuilt binaries cover macOS, Linux and Windows, so Go is not required.

The tool needs a token that can read your billing data, which a default GitHub CLI login cannot. Follow one of these two ways.

### With your GitHub CLI login

This keeps working in every shell. The `user` scope also grants profile write access, so review it first.

```sh
gh auth login   # if you have not signed in yet
gh auth refresh -h github.com -s user
gh extension install am3thyzt/gh-actions-cost
gh actions-cost
```

### With a personal access token (read-only)

This grants no write access and does not need `gh auth login`.

1. [Create a fine-grained token](https://github.com/settings/personal-access-tokens/new) with your own account as the resource owner. Under **Account permissions**, set **Plan** to **Read-only**. No other permission is needed.
2. Run this command, paste the token and press Enter. The token is not shown and stays out of your shell history.

   ```sh
   read -rs GH_TOKEN && export GH_TOKEN
   ```

   In PowerShell 7.1 or later, use `$env:GH_TOKEN = Read-Host -MaskInput`.
3. Install and run the extension in the same shell.

   ```sh
   gh extension install am3thyzt/gh-actions-cost
   gh actions-cost
   ```

While `GH_TOKEN` is set, every `gh` command in that shell uses this token instead of a saved login. Run `unset GH_TOKEN` to go back. Set it again in each new shell before you run the tool.

### Update or remove

```sh
gh extension upgrade actions-cost
gh extension remove actions-cost
```

Removing the extension keeps saved settings. Run `gh actions-cost config reset` first to clear them.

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

![Web dashboard demo with sample data: hover over and select a day with a spike, sort repositories by net cost, open one, then see costs, the previous month and the other language](docs/assets/web-en.gif)

*Recorded with sample data.*

## Reading the report

**Overview** shows metered runner minutes and net Actions cost for the UTC month; step through its chart to see each day's totals and repositories. Explore a date in **Daily**, down to the SKUs of each repository, or a project in **Repositories**. **Costs** compares daily gross and net cost, gives the discount rate and breaks the month down by billing category and SKU, including storage; select a row to see which repositories it came from. Free public runs can add minutes without adding to your bill.

Optionally run `gh actions-cost --budget 25` to compare monthly net Actions cost with a local USD target. This example uses a fictional amount. The tool works without a target and never changes GitHub budgets or stops workflows.

Use `config set lang ja` to remember Japanese or `config set budget 25` to save a local target for the active account. Flags override saved values for one run. See [local settings](docs/en/specification.md#local-settings) for storage and cleanup.

## Billing access

The tool reports on personal accounts only, not organizations. It accepts a GitHub CLI login with the OAuth `user` scope or a fine-grained token with **Plan: Read-only**; see [Install](#install) for both. The narrower `read:user` scope is not enough. Classic personal access tokens have not been tested.

The tool never changes your credentials or saves reports. See [authentication details and billing limits](docs/en/billing.md).

[Specification](docs/en/specification.md) · [Architecture](docs/en/architecture.md) · [Decisions](docs/en/decisions.md) · [Contributing](CONTRIBUTING.md) · [Security](SECURITY.md)
