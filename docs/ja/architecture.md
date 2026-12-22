# アーキテクチャ

[English](../en/architecture.md)

## パッケージの依存関係

`main` は `cmd.Execute()` を呼びます。`cmd` は GitHub クライアントを生成し、設定を読み込み、月次レポートを取得する共通の関数を両画面に渡します。本番コードで `github`、`config`、`tui`、`web` を直接 import できるのは `cmd` だけです。

矢印は **直接 import できる方向** を示します。図にはこのモジュール内のパッケージを載せ、`internal/` は省略しています。

```mermaid
flowchart TD
    entry["main"] --> cmd["cmd"]
    cmd --> config["config"]
    cmd --> gh["github"]
    cmd --> tui["tui"]
    cmd --> web["web"]
    cmd --> output["output"]
    cmd --> usage["usage"]
    web --> output
    web --> i18n["i18n"]
    tui --> i18n
    config --> usage
    gh --> usage
    tui --> usage
    web --> usage
    i18n --> usage
    output --> usage
```

- **集計**　`usage` の依存先は標準ライブラリだけです。集計処理は通信、ファイル操作、表示形式から独立させます。
- **表示**　両画面が `i18n` で翻訳を取得します。Web は `output.Document` の出力形式を再利用し、表示用の情報を加えます。CLI の出力は `cmd → output` を通り、予算設定額を含みません。
- **エラー**　取得失敗時も古いデータを返すときも、`cmd` が GitHub の認証・アクセスエラーを `web.LoadError` に変換します。HTTP の応答は Web が決めます。TUI には元のエラーを渡します。

### 変更時の確認

`go test . -run '^TestArchitecture$'` または `go test ./...` を実行します。[arch_test.go](../../arch_test.go) は OS 固有のファイルも含めて Go の直接 import を検査します。テストも同じルールに従います。例外として、両画面の表示を比較する `internal/web/compare_test.go` だけは TUI と Bubble Tea を import できます。

パッケージの新設や標準ライブラリ以外の依存追加時は、まず依存方向を確認し、許可リストと日英の設計書を一緒に更新します。Cobra は `cmd`、Bubble Tea は `tui`、go-gh は `github`（API・認証）と `cmd`（ブラウザ・端末）で使います。

## 月次レポートを取得する流れ

go-gh で認証中のアカウントを特定し、選択した UTC 暦月の[個人向けレポート](billing.md)を取得します。1ページで取得できる場合、初回は本人確認を含めて2リクエスト、未取得月は追加1リクエストです。日付、リポジトリ、指標の切り替えはローカルで処理します。

```mermaid
sequenceDiagram
    participant UI as TUI / Web
    participant C as cmd
    participant G as github
    participant API as GitHub API
    participant U as usage
    UI->>C: Load(month, refresh)
    C->>G: Client.Usage
    opt 未取得・期限切れ・手動更新
        G->>API: 使用量を取得（保存済みの ETag があれば送信）
        API-->>G: 月次明細または 304
    end
    G-->>C: Snapshot
    C->>U: Build(period, fetchedAt, source)
    U-->>C: Report
    C-->>UI: レポートと任意の予算設定額
    UI->>UI: 日付選択・並び替え・指標切り替え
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
- `internal/tui`: Bubble Tea のモデル。月のデータは `cmd` が渡す読み込み関数からだけ取得します（起動時、月の切り替え時、`r`）。タブ・指標・並べ替え・詳細表示はメモリ上のレポートを使い回します。集計は `internal/usage` に任せ、API の文字列に含まれる制御文字はエスケープします。東アジアの全角文字の幅は独自の表で数えます（幅が曖昧な文字は 1 桁）。レイアウトの規則としきい値は `layout.go` にまとめ、`overview.go` はそれを使って概要のパネルの大きさを決めます。`daydetail.go` は集計、一覧、一覧で選択中の行の内訳を並べるレイアウトを持ち、日の詳細で使います。ほかの詳細表示でも使い回せます。各画面はそこからパネルの大きさを受け取ります。ページ送りやスクロールも同じ大きさを使います。`focus.go` は画面ごとに操作できるパネルを並べ、フォーカス中のパネルを画面ごとに覚えて、移動のキーをそのパネルに渡します。操作できるパネルを画面に追加するときは、ここに加えます。テストでは架空のレポートでモデルを動かし、英語と日本語の全画面を 60×15、80×24、100×30、120×36、160×48、220×70、180×15、75×60（列×行）と、220×70 → 120×36 → 80×24 → 60×15 → 220×70 の連続リサイズで確認します（セルの範囲、パネルが欠けないこと、主要な値、大きな端末での拡張、選択の保持）。
- `internal/i18n`: 英語・日本語のカタログ（名前付きプレースホルダーを持つ埋め込み JSON）。Web 画面と共有します。表示用の書式（米ドルは小数第 2 位まで四捨五入）もここにあります。
- `internal/web`: ループバック専用の Web 画面サーバー（`net/http`）。`Listen` は `127.0.0.1` だけにバインドします。ポート 0 は OS が選び、指定したポートが使用中ならエラーにして、別のポートへ黙って切り替えません。`Dashboard` は `Start` までポートを開かず、起動済みのサーバーを再利用し、`Close` でポートを解放します。リクエストは自分の `127.0.0.1:PORT` か `localhost:PORT` の Host を指定し（DNS リバインディング対策）、他サイトからのもの（`Origin`、`Sec-Fetch-Site`）であってはなりません。再取得は `POST` で、ページ独自のヘッダーも必要です。応答には同一オリジンだけを許す Content Security Policy と `no-store` を付けます。`go:embed` の資材、`internal/i18n` のカタログ、JSON API（`/api/bootstrap`、`/api/report?month=`、`POST /api/refresh`）を配信します。レポートの応答は出力用のスキーマに、日ごとのリポジトリ内訳、Go で計算したローカル予算との比較、画面に出すすべての値を TUI と同じ関数で Go 側で整形したもの（USD は小数第 2 位で四捨五入、分数はそのまま、割合、予算の値、日別と累積の系列）を加えたものです。ブラウザが浮動小数点で丸めることはありません。ページは素の ES モジュールで、`app.js`（状態、ヘッダー、状態の表示、タブ）、`lib.js` と `ui.js`（文字だけを入れる DOM 補助、表、予算）、`chart.js` と `series.js`（SVG の折れ線グラフと切り替え）、画面ごとのモジュール（`overview.js`、`daily.js`、`repos.js`、`costs.js`）から成ります。独自のキャッシュは持たず、TUI と同じコマンドの読み込み関数を毎回通すため、両者はクライアントのスナップショットを共有します。ログは出しません。
- `internal/github`: go-gh で GitHub API を呼ぶ。`Client.Account` はログイン情報を 1 回だけ取得します。`Client.Usage` はスナップショットをメモリに保持し（取得時点で当月なら 15 分、締まった月なら 24 時間、部分的なスナップショットは 1 分）、同じオリジンの次ページだけをたどり、ETag で再検証します。2 ページ目以降の失敗、読めない行、別オリジンへのリンクはギャップコード付きの部分的なレポートにします。取得中にキャンセルされた場合はコンテキストのエラーを返し、何もキャッシュしません。JSON の数値でない数値項目は不明な値として残します。go-gh のデバッグログとディスクキャッシュは無効にし、レスポンス本文をログやディスクに残しません。テストでは `api.ClientOptions.Transport` を差し替え、`internal/github/testdata/` のファイルを返す。
- `internal/usage`: 集計。API や I/O に依存しない純粋な関数で、テーブル駆動テスト。`Build` が明細を正確な小数のまま月次の `Report` にまとめます。`Report.Forecast` と `Report.Budget` は月末予測とローカル予算との比較を求め、レポートには保存しません。
- `internal/output`: レポートから出力用の `Document` を 1 つ作り、JSON または CSV で書き出す。両形式の内容は一致する。
- 各パッケージの `testdata/`: 架空の API レスポンス（JSON）。

`pkg/` は作らない。ほかのモジュールから import させるつもりがないため。

## 決めごと

- interface は `internal/github` ではなく、使う側で定義する。

## 対話画面

コマンドが集計結果とサーバーの起動・終了を管理します。`internal/tui` と `internal/web` はクライアントのキャッシュを通じて同じ集計結果を参照し、更新成功時に差し替えます。更新失敗時は前回の表示にその旨を明記します。Web 資材と `internal/i18n` の共通翻訳 JSON は `go:embed` で同梱します。認証情報は Go 側だけで扱い、テストには架空のデータを使います。

[機能仕様](specification.md)と[設計判断](decisions.md)も参照してください。
