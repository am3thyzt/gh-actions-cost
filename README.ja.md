# gh-actions-cost

[English](README.md)

個人アカウントの GitHub Actions でランナーを何分使い、どのリポジトリで使用量が増え、割引後にいくらかかったかを確認するツールです。

**現在は開発初期で、未リリースです。** ターミナル画面、ローカルの Web 画面、JSON・CSV の出力、`config` コマンドが使えます。

![サンプルデータを使ったターミナル画面のデモ：使用量が急に増えた日を選び、リポジトリとランナーの内訳を開いてから、リポジトリ・コスト・月を比べる](docs/assets/tui-ja.gif)

*サンプルデータで録画しています。*

## 使い方

```sh
gh actions-cost
gh actions-cost --web
gh actions-cost --lang ja --month 2026-06
gh actions-cost --format json
gh actions-cost --month 2026-06 --format csv > usage.csv
gh actions-cost config set lang ja
gh actions-cost config set budget 25
```

`--format` を付けなければターミナル画面が起動します。←/→ でタブ、Tab でパネル、↑/↓ で選択、Enter で詳細、`[` と `]` で月を切り替え、`?` ですべてのキーを表示します。出力は標準出力に、警告は標準エラーに出します。フラグの誤りは終了コード 2、それ以外のエラーは 1 です。詳しくは[出力仕様](docs/ja/specification.md#出力仕様)を参照してください。

`--web` は `127.0.0.1` で Web 画面を起動してブラウザーで開き、Ctrl+C まで動作します。ターミナル画面で `o` を押すと後から起動でき、`q` で両方を終了します。`--port 9876` でポートを指定し（既定は OS が選択）、`--no-open` では URL の表示だけにします。`config set port` と `config set no-open true` で保存できます。ページはターミナル画面と同じ 4 つの画面を持ち、設定を保存せずに言語を切り替えられ、ネットワークから何も読み込みません。必要なファイルはバイナリに同梱します。

初回リリース後の予定: `gh extension install am3thyzt/gh-actions-cost`。

## レポートの見方

**概要**では UTC の暦月ごとにランナーの計測分数と Actions の割引後利用額を表示し、グラフで日を選ぶとその日の合計とリポジトリを確認できます。**日別**で日付を選ぶとリポジトリ別と SKU 別の内訳を、**リポジトリ**でプロジェクトを選ぶと日別の推移を確認できます。**コスト**では日別の割引前金額と割引後利用額を比べ、割引率と、ストレージも含めた課金区分と SKU 別の月の内訳を表示します。行を選ぶとそのリポジトリ別の内訳を確認できます。公開リポジトリの無料実行も分数に含まれることがあります。

任意で `gh actions-cost --budget 25` のように月間予算を米ドルで指定すると、Actions の割引後利用額と比較できます。金額は架空の例です。予算を指定しなくても利用でき、GitHub の予算設定やワークフローの実行には影響しません。

`config set lang ja` で日本語を、`config set budget 25` で現在のアカウントのローカル予算を保存します。フラグによる上書きは今回限りです。保存先と削除方法は[ローカル設定](docs/ja/specification.md#ローカル設定)を参照してください。

## 課金情報へのアクセス

配布バイナリは GitHub CLI の認証を使います。未認証なら `gh auth login` を実行します。API が OAuth の `user` スコープ不足を示した場合は、プロフィールの書き込み権限も含むことを確認した上で `gh auth refresh -h github.com -s user` を実行してください。検証では `read:user` でプランを取得できましたが、課金 API は両方とも失敗しました。[認証方法と課金情報の制約](docs/ja/billing.md)も参照してください。

[機能仕様](docs/ja/specification.md) · [アーキテクチャ](docs/ja/architecture.md) · [設計判断](docs/ja/decisions.md) · [開発への参加](CONTRIBUTING.md) · [セキュリティ](SECURITY.md)
