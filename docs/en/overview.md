# Overview

[日本語](../ja/overview.md)

> **Status:** Not implemented yet. This document describes the planned design. Everything marked **Planned** does not exist yet.

## What it is

`gh-actions-cost` measures GitHub Actions usage (minutes and cost) for a **personal GitHub account**.

- **Planned:** runs as a GitHub CLI extension (`gh actions-cost`).
- **Planned:** also runs as a standalone CLI, without `gh` installed.

## Data sources

| Source | Endpoint | Used for |
| --- | --- | --- |
| Billing usage | `GET /users/{username}/settings/billing/usage` | Billed minutes and cost per product and SKU |
| Workflow runs | `GET /repos/{owner}/{repo}/actions/runs` | Which workflows ran, and when |
| Workflow jobs | `GET /repos/{owner}/{repo}/actions/runs/{run_id}/jobs` | Job duration and runner labels |

Notes on the billing endpoint:

- It needs a fine-grained personal access token with **Plan** read permission.
- It is only available to accounts on the enhanced billing platform.
- **Not verified yet:** whether the token from `gh auth` is enough, or users must pass a fine-grained token.

## Output

- **Planned:** table (default), JSON and CSV.
- **Planned:** a `serve` command that starts a dashboard on localhost.

## Non-goals

- No public website or hosted service. The dashboard (**Planned**) runs only on localhost.
- The current scope is personal accounts. Organization and enterprise billing are out of scope for now.

## See also

- [Architecture](architecture.md)
