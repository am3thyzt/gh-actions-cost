# gh-actions-cost

[English](README.md)

個人アカウントの GitHub Actions 使用量を端末で確認するためのツールです。日別の折れ線グラフから使用量が増えた日を選び、リポジトリ別の内訳を確認できるようにします。

**現在はひな形のみです。** 現在のコマンドは挨拶を表示し、認証ユーザーの情報を問い合わせます。以下の画面とフラグはすべて実装予定です。

## リリース後の利用例（予定）

```sh
gh extension install am3thyzt/gh-actions-cost
gh actions-cost
gh actions-cost --lang ja
gh actions-cost --web --port 9876 --no-open
gh actions-cost --format json
gh actions-cost --format csv > usage.csv
```

矢印キーで移動し、Enter で詳細を表示します。`o` で空きポートにローカル画面を起動し、`q` で両方を終了します。Web 画面は `127.0.0.1` で動作し、必要なファイルはバイナリに同梱します。

## 課金情報へのアクセス

個人の使用量レポートには対応するユーザートークンと Plan の読み取り権限が必要です。既存の `gh` 認証での利用可否、無料枠の消費量、クレジット残高、予算、確定請求額は調査中です。[課金情報の取得元](docs/ja/billing.md)を参照してください。

[機能仕様](docs/ja/specification.md) · [アーキテクチャ](docs/ja/architecture.md) · [設計判断](docs/ja/decisions.md) · [開発への参加](CONTRIBUTING.md) · [セキュリティ](SECURITY.md)
