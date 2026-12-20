# gh-actions-cost

[日本語](README.ja.md)

Track personal GitHub Actions usage from the terminal. Find a spike on a daily line chart and select the date to see which repositories contributed.

**Status — scaffold only.** The current command prints a greeting and queries the signed-in user. All usage views and flags below are planned.

## Planned usage after release

```sh
gh extension install am3thyzt/gh-actions-cost
gh actions-cost
gh actions-cost --lang ja
gh actions-cost --web --port 9876 --no-open
gh actions-cost --format json
gh actions-cost --format csv > usage.csv
```

Use the arrow keys to navigate and Enter for details. Press `o` to start the local dashboard on an available port, then `q` to quit both views. The dashboard runs on `127.0.0.1`. Web assets ship in the binary.

## Billing access

Personal usage reports require Plan read permission on a supported user token. Access through an existing `gh` login needs verification. Allowance consumption, credit balances, budgets and final charges are under investigation. See [billing sources](docs/en/billing.md).

[Specification](docs/en/specification.md) · [Architecture](docs/en/architecture.md) · [Decisions](docs/en/decisions.md) · [Contributing](CONTRIBUTING.md) · [Security](SECURITY.md)
