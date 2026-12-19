# アーキテクチャ

[English](../en/architecture.md)

どこに何があるかをまとめます。今はひな形だけがあり、下の構成は **Planned（予定）** です。

## 全体像

`gh actions-cost` は GitHub API から課金の使用量とワークフローの runs / jobs を取得して集計し、表・JSON・CSV で出力します（または localhost でダッシュボードを出します）。

```text
cmd（フラグ → Options → run）  →  internal/github（API）  →  internal/usage（集計）  →  internal/output（出力）
```

## コードの地図

- `main.go`: `cmd.Execute()` を呼ぶだけ。gh-extension-precompile がルートを build するので、モジュールのルートに置く。
- `cmd/`: cobra のコマンド（`root.go`、`usage.go`、後で `serve.go`）。cli/cli と同じく、フラグを `Options` 構造体に入れて `run` 関数に渡す。`run` 関数がユースケース。
- `internal/github`: go-gh で GitHub API を呼ぶ。テストでは `api.ClientOptions.Transport` を差し替え、`testdata/` のファイルを返す。
- `internal/usage`: 集計。API や I/O に依存しない純粋な関数で、テーブル駆動テスト。
- `internal/output`: 表・JSON・CSV の出力。
- `testdata/`: API レスポンスのサンプル（JSON）。

`pkg/` は作らない。ほかのモジュールから import させるつもりがないため。

## 決めごと

- DDD でいうと、`internal/usage` がドメイン、`internal/github` がインフラ、`internal/output` がプレゼンテーション、`cmd/` の `run` 関数がユースケース。
- interface は `internal/github` ではなく、使う側で定義する。
