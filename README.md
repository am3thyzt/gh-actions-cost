# gh-actions-cost

[日本語](README.ja.md)

A [GitHub CLI](https://cli.github.com/) extension that measures GitHub Actions usage (minutes and cost) for a personal GitHub account.

> **Status:** Not implemented yet. Everything marked **Planned** below does not exist yet.

## Features

- **Planned:** Show Actions usage (minutes and cost) for your personal account, by repository, workflow and month.
- **Planned:** Output as a table (default), JSON or CSV.
- **Planned:** `serve` starts a dashboard on localhost. There is no public website or hosted service.
- **Planned:** Runs as a `gh` extension and as a standalone CLI.

## Installation

Once the first release is published:

```sh
gh extension install am3thyzt/gh-actions-cost
```

## Usage

**Planned.** The commands and flags below may change.

```sh
gh actions-cost usage                 # table
gh actions-cost usage --format json
gh actions-cost usage --format csv > usage.csv
gh actions-cost serve                 # dashboard on localhost
```

### Authentication

The tool reads these APIs:

- `GET /users/{username}/settings/billing/usage`: billed minutes and cost.
  - Needs a fine-grained personal access token with **Plan** read permission.
  - Only available to accounts on the enhanced billing platform.
  - Not verified yet: whether the `gh auth` token is enough.
- Workflow runs and jobs (`/repos/{owner}/{repo}/actions/runs`, `.../runs/{run_id}/jobs`): which workflows used the minutes.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). For where the code lives, see [Architecture](docs/en/architecture.md).

## Security

See [SECURITY.md](SECURITY.md).
