# Design decisions

[日本語](../ja/decisions.md)

## Accepted for the planned release

- Ship one binary per platform. Embed HTML, CSS, plain JavaScript, SVG charts and shared English/Japanese catalogs. This avoids a runtime package manager and CDN requests.
- Use Go `flag` for one command. Validate combinations explicitly. Revisit Cobra if nested commands appear.
- Keep official go-gh for GitHub CLI authentication integration. Billing access still depends on token permissions.
- Delay HTTP startup until requested. Pass the listener from `net.Listen` directly to the server to avoid a race between checking and binding a port.

## Proposed

Evaluate Bubble Tea for cross-platform keyboard and resize handling. Measure indirect dependencies and binary growth before adoption.
