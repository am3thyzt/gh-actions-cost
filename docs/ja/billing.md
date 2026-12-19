# 個人アカウントの課金データ

[English](../en/billing.md)

## 公式仕様で確認した取得元

[個人用レポート](https://docs.github.com/en/rest/billing/usage#get-billing-usage-report-for-a-user)は拡張課金プラットフォームが対象です。両 API は GitHub App ユーザートークンまたは fine-grained PAT に対応し、**Plan の読み取り権限**が必要です。

```http
GET /users/{username}/settings/billing/usage?year=YYYY&month=M
GET /users/{username}/settings/billing/usage/summary?year=YYYY&month=M&product=Actions
```

1. 月別レポートの例には `usageItems[].date`、`repositoryName`、`product`、`sku`、`quantity`、`unitType` があります。Actions の分単位の行だけを日付・リポジトリ別に合計し、SKU も保持します。月指定で十分な粒度が得られるか `day` 指定と照合します。
2. Actions の対象 SKU ごとに `grossAmount`、`discountAmount`、`netAmount` を別々に合計します。割引後の利用額と請求書の確定額を区別します。割引額だけでは追加クレジット適用額を特定できません。丸めは表示時に行います。
3. [サマリー](https://docs.github.com/en/rest/billing/usage#get-billing-usage-summary-for-a-user)は公開プレビューで過去24か月が対象です。リポジトリ・SKU で絞り込み、SKU ごとの総量・割引対象量・差引量の照合に使います。レポートとの二重計上を避けます。

## 残る検証

今回の連携認証では両方とも HTTP 403 でした。通常の `gh auth` での可否は未確認です。対応する認証で完了日と月合計を GitHub Billing と照合し、ランナー種別、リポジトリ名の欠落、使用ゼロを検証します。公開するテストデータは架空のものに限ります。

公式の例からは無料枠上限、換算後の消費量、クレジット残高や充当内訳は確認できません。[予算 API](https://docs.github.com/en/rest/billing/budgets)には組織向けの記載があります。個人予算の取得元は未確認です。確認までは取得不可とし、ジョブ時間や割引総額から推定しません。
