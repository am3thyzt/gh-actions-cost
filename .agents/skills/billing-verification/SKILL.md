---
name: billing-verification
description: Verify personal GitHub Actions billing API access, reconcile Usage and Summary totals, or review claims about runner minutes, discounts, shared compute and budgets.
---

# Verify personal Actions billing

Start with [billing evidence](../../../docs/en/billing.md), the [specification](../../../docs/en/specification.md) and [issue #8](https://github.com/am3thyzt/gh-actions-cost/issues/8). Identify the claim, UTC period and API version under review. Check current [usage](https://docs.github.com/en/rest/billing/usage) and [budget](https://docs.github.com/en/rest/billing/budgets) documentation. Keep previous observations scoped to their date and credential type.

## Protect account data

- For code review, tests and CI, use entirely synthetic rows. Access live data only for an authorized account verification task in a private environment.
- Use the existing authenticated client for read-only requests. Do not change scopes, credentials, budgets or account settings. Disable debug logging and shell tracing. Process responses in memory and emit only field names, status codes and comparison outcomes.
- Never include real amounts, minutes, budgets, account details, repository names, tokens, raw headers, payloads or screenshots in logs, fixtures, commits, issues or PRs. Avoid command arguments containing private filters. If temporary files are necessary, restrict access to the current user outside the checkout and clean up on exit.

## Check access before comparing totals

1. Resolve the active login privately with `GET /user`. A visible plan alone does not establish billing access.
2. Fetch `GET /users/{login}/settings/billing/usage?year=YYYY&month=M`. On 403 or 404, check rate limits and retry guidance first, then login, account eligibility, token type and accepted versus granted scopes. A failed read cannot establish zero usage or a missing feature.
3. If a GitHub CLI OAuth response identifies a missing `user` scope, explain that it also grants profile write access. Offer `gh auth refresh -h github.com -s user` for manual use only. In prior tests `read:user` was insufficient. Check Plan read permission separately for supported fine-grained tokens.
4. If blocked, record the limitation for this run and continue with documentation and synthetic checks. Preserve earlier verified findings.

## Reconcile matching scopes

1. Prefer a closed UTC month and a completed active day. Check for a next-page Link before treating a response as complete. Keep current-day data provisional. Distinguish empty days, explicit zeros, missing fields and failed reads before applying any display fallback.
2. Filter the monthly report to Actions. Accept date-only values and UTC timestamps. Group by UTC day, repository, SKU and unit. Retain missing repositories in an unattributed bucket. Match bare names to owner/name only when ownership is known.
3. Preserve source labels. Map known equivalents such as `Actions Linux` / `actions_linux`, `Minutes` / `minutes` and `GigabyteHours` / `gigabyte-hours` for comparison. Flag unfamiliar units rather than guessing.
4. Parse fractional quantities and amounts as decimals. Sum only minute units for runner time. Include storage in Actions costs. Sum gross, discount and net independently. Check gross minus discounts against net before rounding. Never reconstruct cost from unit price or job duration.
5. Compare the monthly slice with the same Usage query plus `day=D`, including duplicate rows. Cross-check `GET /users/{login}/settings/billing/usage/summary?year=YYYY&month=M&product=Actions` by SKU and unit. Compare report quantity with Summary gross quantity and compare each amount separately. Never add Summary totals to Usage. Repeat with day, repository or SKU filters only as needed.
6. For UI checks, compare Actions product details for the same UTC period and units. Independently free public usage can receive full discounts. Shared compute can include other products. Neither discounts nor runner minutes establish the remaining allowance or credits consumed. Net cost excludes final invoice adjustments. A local target cannot establish the configured GitHub budget.

## Report findings

Record the check date, API version, credential type, comparison scope, result and remaining questions. On mismatch, check filters, completeness, units and rounding before changing calculations. Reproduce discrepancies with invented examples.

| Status | Evidence |
| --- | --- |
| Verified | Observed directly for the stated scope |
| Documented | Supported by a cited official source |
| Derived | Computed from established inputs with a stated formula |
| Unavailable | No supported source identified in the reviewed interfaces |
| Unverified | Evidence or access insufficient |

When updating docs, edit the English guide first and mirror it in the [Japanese guide](../../../docs/ja/billing.md). Review the complete diff for private data before publication.
