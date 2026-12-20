# Design decisions

[日本語](../ja/decisions.md)

## Accepted for the planned release

- Ship one binary per platform. Embed HTML, CSS, plain JavaScript, SVG charts and shared English/Japanese catalogs. This avoids a runtime package manager and CDN requests.
- Use Cobra for the nested `config` commands, help and flag validation. Explicit flag detection preserves the difference between an omitted budget and `--budget 0`.
- Keep official go-gh for GitHub CLI authentication integration. Billing access still depends on token permissions.
- Delay HTTP startup until requested. Pass the listener from `net.Listen` directly to the server to avoid a race between checking and binding a port.

## Billing decisions

- Use the monthly report for all four views. [Verification](billing.md) matched daily and repository totals. Workflow timing cannot reliably reproduce billed minutes.
- Call the fourth tab **Costs**. Keep runner minutes, gross cost, discounts and net cost separate. Discounts also cover independently free usage, and other products can draw on shared compute. Defer allowance balances, credit attribution and invoice totals.
- Compare net Actions cost against an optional local target. Personal GitHub budget settings have no identified public read endpoint. An account-wide monthly comparison can differ from a scoped budget or one created mid-month.
- Request no automatic scope changes. Explain the OAuth permission only when access fails and the response identifies the missing scope.

## Dependency policy

Target three direct Go dependencies for the first release. Keep go-gh for authentication, Cobra for commands and Bubble Tea for keyboard input, resizing and terminal restoration. Only go-gh is present in the scaffold. Record the transitive dependency and binary size changes when adding the others.

Use the standard library for JSON settings and HTTP. Two settings do not justify adding Viper. Draw terminal charts with Unicode and web charts with SVG. Ship everything in one binary per platform.
