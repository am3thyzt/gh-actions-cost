# Design decisions

[日本語](../ja/decisions.md)

## Accepted for the planned release

- Ship one binary per platform. Embed HTML, CSS, plain JavaScript, SVG charts and shared English/Japanese catalogs. This avoids a runtime package manager and CDN requests.
- Use Go `flag` for one command. Validate combinations explicitly. Revisit Cobra if nested commands appear.
- Keep official go-gh for GitHub CLI authentication integration. Billing access still depends on token permissions.
- Delay HTTP startup until requested. Pass the listener from `net.Listen` directly to the server to avoid a race between checking and binding a port.

## Billing decisions

- Use the monthly report for all four views. [Verification](billing.md) matched daily and repository totals. Workflow timing cannot reliably reproduce billed minutes.
- Call the fourth tab **Costs**. Keep runner minutes, gross cost, discounts and net cost separate. Discounts also cover independently free usage, and other products can draw on shared compute. Defer allowance balances, credit attribution and invoice totals.
- Compare net Actions cost against an optional local target. Personal GitHub budget settings have no identified public read endpoint. An account-wide monthly comparison can differ from a scoped budget or one created mid-month.
- Request no automatic scope changes. Explain the OAuth permission only when access fails and the response identifies the missing scope.

## Proposed

Evaluate Bubble Tea for cross-platform keyboard and resize handling. Measure indirect dependencies and binary growth before adoption.
