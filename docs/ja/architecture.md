# アーキテクチャ

[English](../en/architecture.md)

どこに何があるかをまとめます。今はひな形だけがあり、下の構成は **Planned（予定）** です。

## 全体像

更新時に課金データを取得し、月別の集計結果を各画面で共有します。ワークフロー別の分析は将来の対象です。

```text
cmd（フラグ → Options → run）  →  internal/github（API）  →  internal/usage（集計）  →  internal/output（出力）
```

## コードの地図

- `main.go`: `cmd.Execute()` を呼ぶだけ。gh-extension-precompile がルートを build するので、モジュールのルートに置く。
- `cmd/`: Go 標準の `flag` で引数を解析・検証し、`Options` を `run` に渡す。
- `internal/github`: go-gh で GitHub API を呼ぶ。テストでは `api.ClientOptions.Transport` を差し替え、`testdata/` のファイルを返す。
- `internal/usage`: 集計。API や I/O に依存しない純粋な関数で、テーブル駆動テスト。
- `internal/output`: JSON・CSV の出力。
- `testdata/`: API レスポンスのサンプル（JSON）。

`pkg/` は作らない。ほかのモジュールから import させるつもりがないため。

## 決めごと

- interface は `internal/github` ではなく、使う側で定義する。

## 対話画面

コマンドが集計結果とサーバーの起動・終了を管理します。`internal/tui` と `internal/web` は同じ集計結果を参照し、更新成功時に差し替えます。更新失敗時は前回の表示にその旨を明記します。Web 資材と `internal/i18n` の共通翻訳 JSON は `go:embed` で同梱します。認証情報は Go 側だけで扱い、テストには架空のデータを使います。

[機能仕様](specification.md)と[設計判断](decisions.md)も参照してください。
