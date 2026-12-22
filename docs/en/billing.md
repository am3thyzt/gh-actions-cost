# Billing API

[日本語](../ja/billing.md)

## Overview

Personal accounts, checked 2026-12-20. The planned views should share a monthly snapshot. Failure to retrieve the entire month is never zero usage.

| Status | Evidence |
| --- | --- |
| Verified | Observed in a live API request |
| Documented | Described in official documentation |
| Derived | Computable from verified inputs |
| Unavailable | No corresponding official retrieval method identified in the reviewed sources |
| Unverified | Insufficient evidence or access |

## Authentication

- **Verified** — With an existing GitHub CLI OAuth login, `GET /user` returned a login but omitted `plan`. Both monthly requests below returned **404** and advertised `user` in `X-Accepted-OAuth-Scopes`. The CLI diagnosed a missing scope. The report's documented status list omits 404. A previous integration received 403 on both endpoints.
- **Verified** — In the tested GitHub CLI session, adding `read:user` exposed `plan.name` but both billing reads still returned 404. Adding `user` made both return 200 with the existing OAuth login. No separate PAT was needed. For a confirmed scope mismatch, offer `gh auth refresh -h github.com -s user` with an explanation of the broader access. Never run it automatically.
- **Documented** — Start with `gh auth status` and resolve the current login via `gh api user --jq .login`. The private profile response (OAuth/classic PAT with `read:user` or `user`) can include `plan.name`. The report requires enhanced billing. GitHub describes the new platform as generally available.
- **Documented** — Both billing reads list fine-grained PATs and GitHub App **user** tokens with **Plan (read)**. Installation tokens are not listed. The OAuth `user` scope includes profile write access. Obtain consent before broadening access.
- **Verified** — On 2026-12-22 the account owner tested a fine-grained PAT whose only added permission was Plan (read-only). Both monthly requests for a closed month returned 200. The check covered status codes only, not totals. It needs no profile write access, unlike the OAuth `user` scope. `GH_TOKEN` takes precedence over the saved GitHub CLI login.
- **Unverified** — Classic PAT tests remain open. On 403 check rate headers, token type, permissions and account eligibility. On 404 also check the authenticated login and accepted scopes. Keep credentials and reports out of logs.

## API Endpoints

**Documented** — Substitute the authenticated login and explicit UTC year and month.

```http
GET /users/{username}/settings/billing/usage?year=YYYY&month=M
GET /users/{username}/settings/billing/usage/summary?year=YYYY&month=M&product=Actions
```

Both accept `day`. Summary is in public preview, covers the past 24 months and accepts `repository=owner/repo`, case-insensitive `product` and `sku` filters (case insensitivity is specified only for product). Report retention is **Unverified**.

## Response Schema

**Documented** — Both examples contain a JSON object with a `usageItems` array. Summary also shows `timePeriod` and `user`. Types below come from examples.

| Fields | JSON type | Meaning |
| --- | --- | --- |
| `date`, `repositoryName` | string | Report billing day and repository attribution |
| `product`, `sku`, `unitType` | string | Product, billing category and unit |
| `quantity` | number | Report metered units |
| `pricePerUnit` | number | USD per unit |
| `grossAmount`, `discountAmount`, `netAmount` | number | USD before discounts, discount total and billable usage |
| `grossQuantity`, `discountQuantity`, `netQuantity` | number | Summary units before discounts, discounted units and remaining billable units per SKU |

The examples use different SKU formats (`Actions Linux` and `actions_linux`). Preserve the original labels. Missing or null measurements should remain unknown.

## Data Availability

**Documented** — In the GitHub.com OpenAPI descriptions for `2022-11-28` and `2026-03-10`, report items require all listed fields except `repositoryName`. Summary declares optional top-level `repository`, `product` and `sku`. Both versions declare report `quantity` as an integer.

**Verified** — Both API versions returned fractional storage quantities. Parse `quantity` as a decimal even when the minute samples are integral. The sample's extra Summary selector agrees with the schema.

**Verified** — Both monthly responses contained the fields and types above without missing or null item values in the sample. With `product=Actions`, Summary also returned a top-level `product` absent from the example. The current and previous monthly reports succeeded. **Unverified** — Other omission conditions and full reconciliation with the Billing usage view.

## Monthly Allowance

**Verified** — The authenticated profile's `plan` object provided a name but no Actions allocation. Public standard runner usage appeared in the report with positive gross cost and a full discount. Such rows can increase both reported minutes and discounts without drawing on included compute. Neither response identified the funding source per row.

**Derived** — The plan name can select a published reference limit. Keep any lookup dated and separate from account-specific balances. A sum of Actions discounts can include independently free usage and omit shared consumption by other products. It cannot establish the remaining allowance.

**Documented** — Included compute is a shared USD amount. The current plan table lists GitHub Free at $12 and Pro at $18 monthly. Recheck the table before use. Metered periods begin on the first at 00:00 UTC and end before the next month. The allowance resets at cycle start. Payment dates may differ.

- Private repositories draw on the owner's allowance for standard hosted jobs. Cloud sandbox compute and memory share it without priority. Storage has separate rules.
- Standard hosted public jobs and self-hosted runners consume no included compute. Public larger runners are billable. Larger runner eligibility for included compute is documented for Team and Enterprise Cloud.
- Workflow elapsed time can include waits and parallelism. GitHub displays billable private hosted job minutes rounded up per job. Report quantity uses the SKU unit. Eligible compute costs depend on the runner rate (OS and size). A fixed OS multiplier cannot recover shared USD consumption.

**Unavailable** — No direct personal allowance limit, actual draw or balance identified in these responses. With independently confirmed limit and draw, remaining USD is limit minus draw and percent used is 100 × draw / positive limit. Otherwise show N/A. **Unverified** — Actual allowance draw by runner and OS.

## Daily Usage

**Verified** — Monthly rows carried UTC timestamps ending in `Z` where the example shows just a date. For one completed active day, the monthly UTC slice matched the day query row for row. The previous month included both boundary dates. Current-day rows were present. No explicit zero-quantity rows were observed.

**Verified** — A missing Actions day in a historical monthly report also returned no Actions rows in both day queries. That is an empty result, not an explicit zero. Summary accepted a month 23 months before the current month and rejected offsets 24 and 25 with HTTP 400. Report accepted all three requests, but empty Actions results do not prove retention.

**Unverified** — General gap semantics, exact cutoff and reporting lag. Preserve missingness in source data even when aggregating with a zero fallback.

## Repository Breakdown

**Verified** — For a closed UTC day, we compared repository minute totals with jobs from completed workflow runs. We summed each job's elapsed seconds from `started_at` to `completed_at` and separately rounded each job up to a minute. Raw elapsed time differed from the report. The rounded sum matched a public standard Linux sample and differed in a private sample that included non-successful jobs. No cause was established. The report supplies no job key to join these observations. Use billing totals for usage and keep job timing separate.

**Verified** — The report returned bare repository names where the example shows owner/name. The Summary filter used `owner/repository` and matched local totals for the tested repository. Retain an unattributed bucket for missing names. Neither example provides workflow attribution. Defer Runs and Jobs reads to separate runtime analysis.

## Credits

**Documented** — The two reviewed REST versions expose personal usage, usage summary, AI credit usage and premium request usage under user billing settings. The AI endpoint measures a different product. No personal Actions credit ledger, budget or invoice read appeared in either specification. A live GraphQL `User` field-name check also revealed no corresponding direct field (**Verified**, limited to that type).

**Unavailable** — No separate general-purpose personal Actions USD credit program or official ledger was established. Grant, balance, expiry, monthly, daily and repository allocations, sharing and priority relative to included compute remain **Unverified**. Copilot AI credits are separate. A feature may consume both AI credits and Actions compute. Never attribute combined discounts to additional credits.

## Budgets

**Documented** — Personal budgets can cover an account or a repository. Alerts are available at 75%, 90% and 100%. Spending can count against overlapping product and SKU budgets. Exhausting any applicable stopping budget can prevent further use even if another has room. Never sum budget balances to predict remaining capacity.

**Documented** — Personal owners can set budgets in Billing. The REST budget routes reviewed are organization-scoped. Their user scope concerns Copilot AI credits. Budgets can track a product or SKU and have repository scope where supported. Alerts allow continued spending. A stopping budget can block further metered Actions usage at the threshold. Earlier spending before budget creation can be excluded.

**Unavailable** — No personal Actions budget API identified for monthly limit, spend, balance or utilization. A manual target is only a local comparison. It cannot enforce a GitHub spending limit.

**Verified** — In a single account-wide Actions comparison, the displayed budget spend and the monthly sum of `netAmount` agreed at display precision. One match cannot establish general equivalence, particularly for overlapping budgets or partial months. Neither payload provided the configured limit.

**Derived** — The [Costs view](specification.md#optional-local-budget) can compare monthly Actions net cost with a user-supplied USD target. For a positive target, percent used is 100 × net / target. Display the difference as remaining or over target. Never subtract the plan allowance again.

## Actual Charges

**Verified** — For a closed month, the Actions report and Summary agreed by SKU and unit on gross quantity and all three amounts. Both REST versions returned matching report totals for that month.

**Documented** — To compare with Billing, select Actions under product details. The overview's current metered usage covers the whole account before discounts. Match the UTC period and include storage for an all-Actions comparison. Compare gross, discount and net separately. Check shared compute in its own view. Use Payment history for amounts paid and the receipt for any itemized taxes or adjustments. **Unverified** — Product-detail and receipt reconciliation.

**Documented** — Billing reports define `grossAmount - discountAmount = netAmount` in equivalent report columns for the same usage and precision. Discounts can include plan coverage, public standard and self-hosted usage. Net represents metered cost for that scope. A current snapshot is provisional. Taxes, other products, credits or adjustments require separate evidence. **Unavailable** — Final payment from these fields. Reconcile with Payment history and the issued receipt.

## Aggregation Rules

**Verified** — After mapping SKU and unit labels (including `GigabyteHours` to `gigabyte-hours`), report quantities matched Summary gross quantities and all three amounts matched by SKU for the month, selected day and selected repository. A SKU filter reproduced the corresponding Summary subset. Gross minus discount equaled net for sampled amounts and monthly Summary quantities. Quantity times unit price did not always exactly reproduce gross cost. Use returned amounts.

1. Filter Actions locally. Sum minute rows only for minutes. Preserve SKU and unit. Sum each USD column independently across applicable rows, including non-minute usage for total Actions cost. Round only for display.
2. Compare Summary by matching scope, unit and SKU. Never add the two sources. Check the amount identity before rounding.
3. Apply the [forecast and fallback rules](specification.md#provisional-and-incomplete-data). Zero substitution is a calculation policy, separate from the verified observations above.

## Rate Limits and Caching

**Documented** — Ordinary authenticated user requests generally share 5,000 requests/hour. Monitor rate and retry headers. Neither user endpoint lists pagination parameters. Check for a next-page Link. Use conditional GET when validators are present. Authenticated 304 responses spare primary quota.

**Verified** — Both endpoints sent ETags and private 60-second cache directives with no next-page Link. Revalidating an unchanged previous-month report with `If-None-Match` returned 304. Large-report pagination remains **Unverified**.

**Derived** — With one complete page, the minimum is two cold reads (identity and report), one per uncached month, zero per local day or repository selection. Summary adds one optional validation read. Cache in memory per host, account and period for 15 minutes this month or 24 hours for closed months. Allow manual refresh and mark stale results. These intervals are recommendations.

## Known Limitations

**Unverified** — Before enabling allowance or credit views, independently reconcile a closed month and completed day with Billing using matching products, timezone and units. Publish only synthetic examples.

## References

Checked 2026-12-20.

- [Billing](https://docs.github.com/en/billing) · [Actions](https://docs.github.com/en/actions) · [Usage REST](https://docs.github.com/en/rest/billing/usage) · [Budgets REST](https://docs.github.com/en/rest/billing/budgets)
- [Authenticated user](https://docs.github.com/en/rest/users/users#get-the-authenticated-user) · [OAuth scopes](https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/scopes-for-oauth-apps)
- [Actions billing](https://docs.github.com/en/billing/concepts/product-billing/github-actions) · [Job time](https://docs.github.com/en/actions/how-tos/monitor-workflows/view-job-execution-time) · [Billing cycles](https://docs.github.com/en/billing/concepts/billing-cycles)
- [Reports](https://docs.github.com/en/billing/reference/billing-reports) · [Budget behavior](https://docs.github.com/en/billing/concepts/budgets-and-alerts) · [Spending](https://docs.github.com/en/billing/how-tos/products/estimate-spending) · [Payment history](https://docs.github.com/en/billing/how-tos/set-up-payment/manage-payment-info)
- [Rate limits](https://docs.github.com/en/rest/using-the-rest-api/rate-limits-for-the-rest-api) · [Conditional requests](https://docs.github.com/en/rest/using-the-rest-api/best-practices-for-using-the-rest-api)
- [GitHub.com OpenAPI](https://github.com/github/rest-api-description/tree/main/descriptions/api.github.com) · [Workflow runs](https://docs.github.com/en/rest/actions/workflow-runs) · [Workflow jobs](https://docs.github.com/en/rest/actions/workflow-jobs)
- [Personal budget setup](https://docs.github.com/en/billing/how-tos/set-up-budgets) · [Shared compute](https://docs.github.com/en/billing/concepts/product-billing/cloud-and-local-sandboxes)
