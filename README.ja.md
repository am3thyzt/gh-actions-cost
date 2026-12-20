# gh-actions-cost

[English](README.md)

個人アカウントの GitHub Actions でランナーを何分使い、どのリポジトリで使用量が増え、割引後にいくらかかったかを確認するツールです。

**現在はひな形のみです。** 現在のコマンドは挨拶を表示し、認証ユーザーの情報を問い合わせます。以下の画面とフラグはすべて実装予定です。

## リリース後の利用例（予定）

```sh
gh extension install am3thyzt/gh-actions-cost
gh actions-cost
gh actions-cost --lang ja
gh actions-cost config set lang ja
gh actions-cost --month 2026-06 --format json
gh actions-cost --web --port 9876 --no-open
gh actions-cost --format json
gh actions-cost --format csv > usage.csv
```

矢印キーで移動し、Enter で詳細を表示します。`o` で空きポートにローカル画面を起動し、`q` で両方を終了します。Web 画面は `127.0.0.1` で動作し、必要なファイルはバイナリに同梱します。

## レポートの見方

**概要**では UTC の暦月ごとにランナーの計測分数と Actions の割引後利用額を表示します。**日別**で日付を、**リポジトリ**でプロジェクトを選ぶと内訳を確認できます。**コスト**ではストレージも含めて課金区分ごとに割引前金額、割引額、割引後利用額を表示します。公開リポジトリの無料実行も分数に含まれることがあります。

任意で `gh actions-cost --budget 25` のように月間予算を米ドルで指定すると、Actions の割引後利用額と比較できます。金額は架空の例です。予算を指定しなくても利用でき、GitHub の予算設定やワークフローの実行には影響しません。

`config set lang ja` で日本語を、`config set budget 25` で現在のアカウントのローカル予算を保存します。フラグによる上書きは今回限りです。保存先と削除方法は[ローカル設定](docs/ja/specification.md#ローカル設定)を参照してください。

## 課金情報へのアクセス

配布バイナリは GitHub CLI の認証を使います。未認証なら `gh auth login` を実行します。API が OAuth の `user` スコープ不足を示した場合は、プロフィールの書き込み権限も含むことを確認した上で `gh auth refresh -h github.com -s user` を実行してください。検証では `read:user` でプランを取得できましたが、課金 API は両方とも失敗しました。[認証方法と課金情報の制約](docs/ja/billing.md)も参照してください。

[機能仕様](docs/ja/specification.md) · [アーキテクチャ](docs/ja/architecture.md) · [設計判断](docs/ja/decisions.md) · [開発への参加](CONTRIBUTING.md) · [セキュリティ](SECURITY.md)
