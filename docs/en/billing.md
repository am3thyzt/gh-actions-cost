# Billing data for personal accounts

[日本語](../ja/billing.md)

## Documented sources

The [user report](https://docs.github.com/en/rest/billing/usage#get-billing-usage-report-for-a-user) requires enhanced billing. Both user endpoints support GitHub App user tokens and fine-grained personal access tokens with **Plan: read**.

```http
GET /users/{username}/settings/billing/usage?year=YYYY&month=M
GET /users/{username}/settings/billing/usage/summary?year=YYYY&month=M&product=Actions
```

1. Start with the monthly report. Its example includes `usageItems[].date`, `repositoryName`, `product`, `sku`, `quantity` and `unitType`. Filter Actions and sum only minute rows by date and repository. Keep SKU detail. Check monthly granularity against a `day` query before relying on a single fetch.
2. Sum Actions `grossAmount`, `discountAmount` and `netAmount` separately across relevant SKUs. Label net usage cost separately from final invoiced charges. A discount alone cannot identify credit use. Preserve decimal precision until display.
3. The [summary](https://docs.github.com/en/rest/billing/usage#get-billing-usage-summary-for-a-user) is in public preview with a 24-month window. It supports repository and SKU filters. Cross-check gross, discount and net quantities by SKU. Never add these totals to the report.

## Verification still needed

The two reads returned HTTP 403 with the integration credential. This establishes no general result for ordinary `gh auth` sessions. Check access with a supported credential, compare complete days and the month against GitHub Billing, and test different runner types, missing repositories and zero usage. Publish synthetic fixtures only.

The examples do not establish allowance limits, weighted consumption, credit balances or credit allocation. The [budgets API](https://docs.github.com/en/rest/billing/budgets) documents organization budgets. A personal budget source remains unverified. Keep those fields unavailable until verified. Never infer them from job duration or combined discounts.
