# アーキテクチャ

[English](../en/architecture.md)

どこに何があるかをまとめます。`cmd/`、`internal/config`、`internal/github`、`internal/usage`、`internal/output` は実装済みで、`internal/tui`、`internal/web`、`internal/i18n` は **Planned（予定）** です。

## 全体像

go-gh で認証中のアカウントを特定し、選択した UTC 暦月の[個人向けレポート](billing.md)を取得します。1ページで取得できる場合、初回は本人確認を含めて2リクエスト、未取得月は追加1リクエストです。日付、リポジトリ、指標の切り替えはローカルで処理します。

```text
internal/github → 月次明細 → internal/usage → Actions レポート
                                               ├─ internal/output（JSON・CSV）
                                               └─ TUI・Web（任意でローカル予算と比較）
```

ホスト・アカウント・UTC 暦月ごとに結果をメモリで保持します。更新時に保存済みの ETag を使って再検証し、HTTP 304 なら同じ結果を再利用します。失敗時に別のアカウントや月の結果は表示しません。403 や 404 だけで権限不足と判断せず、手動の再認証を案内する前にレート制限と API が要求する OAuth スコープを確認します。

## 集計の責務

- 数量と金額は小数として読み取り、UTC タイムスタンプと日付だけの値に対応します。Actions の行を UTC の日付、リポジトリ、SKU、単位で集計します。ランナー分数には分単位だけを、金額にはストレージも含めます。
- 返された割引前金額、割引額、割引後利用額を別々に集計します。予算との比較まで精度を保持し、表示時に丸めます。欠損はゼロと区別します。
- [ローカル予算との比較](specification.md#任意のローカル予算)はレポートと指定額の組み合わせごとに Go 側で一度計算し、両画面で共有します。ブラウザには表示用データだけを渡します。予算を API リクエスト、キャッシュキー、エクスポートに含めません。
- Summary は調査時の照合用です。通常の更新では Summary、リポジトリ情報、Runs、Jobs の取得は不要です。

## コードの地図

- `main.go`: `cmd.Execute()` を呼ぶだけ。gh-extension-precompile がルートを build するので、モジュールのルートに置く。
- `cmd/`: Cobra でコマンドを構成し、通信前に明示指定を検証して、解決済みの `Options` を `run` に渡します。設定操作ではアカウント別の項目だけ本人確認が必要です。
- `internal/config`: `encoding/json` と `os.UserConfigDir()` を使います。ホスト・数値ユーザー ID ごとに予算を管理し、更新時は他のアカウントの設定を保持します。ファイルがなければ既定値を使い、不正なファイルは上書きせずエラーを示します。
- `internal/tui`: Bubble Tea でキー入力と画面サイズ変更を処理します。集計は `internal/usage` に集約します。
- `internal/github`: go-gh で GitHub API を呼ぶ。`Client.Account` はログイン情報を 1 回だけ取得します。`Client.Usage` はスナップショットをメモリに保持し（取得時点で当月なら 15 分、締まった月なら 24 時間、部分的なスナップショットは 1 分）、同じオリジンの次ページだけをたどり、ETag で再検証します。2 ページ目以降の失敗、読めない行、別オリジンへのリンクはギャップコード付きの部分的なレポートにします。取得中にキャンセルされた場合はコンテキストのエラーを返し、何もキャッシュしません。JSON の数値でない数値項目は不明な値として残します。go-gh のデバッグログとディスクキャッシュは無効にし、レスポンス本文をログやディスクに残しません。テストでは `api.ClientOptions.Transport` を差し替え、`internal/github/testdata/` のファイルを返す。
- `internal/usage`: 集計。API や I/O に依存しない純粋な関数で、テーブル駆動テスト。`Build` が明細を正確な小数のまま月次の `Report` にまとめます。`Report.Forecast` と `Report.Budget` は月末予測とローカル予算との比較を求め、レポートには保存しません。
- `internal/output`: レポートから出力用の `Document` を 1 つ作り、JSON または CSV で書き出す。両形式の内容は一致する。
- 各パッケージの `testdata/`: 架空の API レスポンス（JSON）。

`pkg/` は作らない。ほかのモジュールから import させるつもりがないため。

## 決めごと

- interface は `internal/github` ではなく、使う側で定義する。

## 対話画面

コマンドが集計結果とサーバーの起動・終了を管理します。`internal/tui` と `internal/web` は同じ集計結果を参照し、更新成功時に差し替えます。更新失敗時は前回の表示にその旨を明記します。Web 資材と `internal/i18n` の共通翻訳 JSON は `go:embed` で同梱します。認証情報は Go 側だけで扱い、テストには架空のデータを使います。

[機能仕様](specification.md)と[設計判断](decisions.md)も参照してください。
