# gh-actions-cost

[English](README.md)

個人の GitHub アカウントの GitHub Actions の使用量（分数と費用）を計測する [GitHub CLI](https://cli.github.com/) 拡張です。

> **状態:** まだ実装していません。下で **Planned（予定）** と書いたものはまだありません。

## できること

- **Planned（予定）:** 個人アカウントの Actions の使用量（分数と費用）を、リポジトリ・ワークフロー・月ごとに表示する。
- **Planned（予定）:** 表（既定）、JSON、CSV で出力する。
- **Planned（予定）:** `serve` で localhost にダッシュボードを出す。公開の Web サイトやホスティングするサービスは作りません。
- **Planned（予定）:** `gh` 拡張としても、単体の CLI としても動く。

## インストール

最初のリリースを公開したあとは、次のコマンドで入れられます。

```sh
gh extension install am3thyzt/gh-actions-cost
```

## 使い方

**Planned（予定）**。コマンドやフラグは変わることがあります。

```sh
gh actions-cost usage                 # 表
gh actions-cost usage --format json
gh actions-cost usage --format csv > usage.csv
gh actions-cost serve                 # localhost のダッシュボード
```

### 認証

次の API を読みます。

- `GET /users/{username}/settings/billing/usage`: 課金対象の分数と費用。
  - fine-grained personal access token の **Plan** の読み取り権限が必要です。
  - 拡張課金プラットフォーム（enhanced billing platform）を使っているアカウントでしか使えません。
  - 未確認: `gh auth` のトークンで足りるかどうか。
- ワークフローの runs と jobs（`/repos/{owner}/{repo}/actions/runs`、`.../runs/{run_id}/jobs`）: どのワークフローが分数を使ったか。

## 開発に参加する

[CONTRIBUTING.md](CONTRIBUTING.md) を参照してください。コードの置き場所は[アーキテクチャ](docs/ja/architecture.md)にあります。

## セキュリティ

[SECURITY.md](SECURITY.md) を参照してください。
