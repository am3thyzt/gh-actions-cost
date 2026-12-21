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

Target three direct Go dependencies for the first release. Keep go-gh for authentication, Cobra for commands and Bubble Tea for keyboard input, resizing and terminal restoration. Record the transitive dependency and binary size changes when adding each one.

- **Cobra v1.10.2** (Apache-2.0) adds `spf13/pflag` (BSD-3-Clause) and, on Windows only, `inconshreveable/mousetrap` (Apache-2.0) to the build. With the CLI, settings, API client and exports, a stripped linux/amd64 binary grew from about 7.7 MB (scaffold) to 10.2 MB.

- **Bubble Tea v2.4.1** (`charm.land/bubbletea/v2`, the latest stable release and its official module path; MIT) adds its Charm terminal modules `ultraviolet`, `colorprofile`, `x/ansi`, `x/term`, `x/termios` and `x/windows`, with `muesli/cancelreader`, `xo/terminfo`, `clipperhouse/displaywidth`, `clipperhouse/uax29`, `mattn/go-runewidth` (all MIT), `bits-and-blooms/bitset` and `golang.org/x/sync` (BSD-3-Clause). The TUI's `b` key uses go-gh's `browser` package, which adds `cli/browser` (BSD-2-Clause) and `google/shlex` (Apache-2.0). No other direct dependency was added: Lip Gloss and Bubbles are not used, and text width uses a small table instead of a width library. The stripped linux/amd64 binary grew from 10.2 MB to 12.3 MB. Known-vulnerability checks run in the `govulncheck` workflow.

Use the standard library for JSON settings and HTTP. The dashboard server (`net/http`, `go:embed`) added no module; the stripped linux/amd64 binary grew from 12.3 MB to 13.4 MB. Two settings do not justify adding Viper. Draw terminal charts with Unicode and web charts with SVG. Ship everything in one binary per platform.
