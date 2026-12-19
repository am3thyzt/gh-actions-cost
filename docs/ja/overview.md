# 概要

[English](../en/overview.md)

> **状態:** まだ実装していません。このドキュメントは予定している設計を書いたものです。**Planned（予定）** と書いたものはまだありません。

## どういうツールか

`gh-actions-cost` は、**個人の GitHub アカウント**の GitHub Actions の使用量（分数と費用）を計測するツールです。

- **Planned（予定）:** GitHub CLI の拡張（`gh actions-cost`）として動く。
- **Planned（予定）:** `gh` がなくても、単体の CLI として動く。

## データ元

| データ | エンドポイント | 使い道 |
| --- | --- | --- |
| 課金の使用量 | `GET /users/{username}/settings/billing/usage` | 製品・SKU ごとの課金対象の分数と費用 |
| ワークフローの実行 | `GET /repos/{owner}/{repo}/actions/runs` | どのワークフローがいつ動いたか |
| ワークフローのジョブ | `GET /repos/{owner}/{repo}/actions/runs/{run_id}/jobs` | ジョブの所要時間とランナーのラベル |

課金のエンドポイントについて:

- fine-grained personal access token の **Plan** の読み取り権限が必要です。
- 拡張課金プラットフォーム（enhanced billing platform）を使っているアカウントでしか使えません。
- **未確認:** `gh auth` のトークンで足りるのか、fine-grained トークンを別に渡してもらう必要があるのか。

## 出力

- **Planned（予定）:** 表（既定）、JSON、CSV。
- **Planned（予定）:** `serve` コマンドで、localhost にダッシュボードを出す。

## やらないこと

- 公開の Web サイトやホスティングするサービスは作りません。ダッシュボード（**Planned（予定）**）は localhost でだけ動きます。
- 今の対象は個人アカウントです。Organization や Enterprise の課金は当面対象外です。

## 関連

- [アーキテクチャ](architecture.md)
