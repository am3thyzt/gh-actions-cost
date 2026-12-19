# アーキテクチャ

[English](../en/architecture.md)

> **状態:** Planned（予定）。今のリポジトリには `gh extension create --precompiled=go` のひな形しかありません。このドキュメントは目指す構成を書いたものです。

## 構成

```text
.
├── main.go               # cmd.Execute() を呼ぶだけ
├── cmd/                  # cobra のコマンド
│   ├── root.go
│   ├── usage.go
│   └── serve.go          # Planned（後で追加）
├── internal/
│   ├── github/           # go-gh で GitHub API を呼ぶ
│   ├── usage/            # 集計ロジック（純粋な関数）
│   └── output/           # table / json / csv
└── testdata/             # API レスポンスのサンプル（JSON）
```

`pkg/` は作りません。このモジュールのコードをほかのモジュールから import させるつもりはないので、`main` と `cmd` 以外はすべて `internal/` に置きます。

## パッケージ

### `main.go`（モジュールのルート）

`main.go` はモジュールのルートに置き、`cmd.Execute()` を呼ぶだけにします。`cli/gh-extension-precompile` はリポジトリのルートで `go build` するので、`main` パッケージはルートにある必要があります。

### `cmd/`

cobra のコマンドです。`root.go`、`usage.go`、後で `serve.go` を置きます。各コマンドは `cli/cli` と同じ形にします。

1. フラグは `Options` 構造体（例: `UsageOptions`）に入れる。
2. `RunE` はその構造体を `run` 関数（例: `runUsage(opts *UsageOptions) error`）に渡す。
3. `run` 関数がユースケース層を兼ねる。`internal/github` を呼び、データを `internal/usage` に渡し、結果を `internal/output` で書き出す。

テストでは、フラグを解析せずに `Options` を組み立てて `run` 関数を直接呼べます。

### `internal/github`

`github.com/cli/go-gh/v2` で GitHub REST API を呼びます。API のレスポンスを `internal/usage` が使う型に変換します。

テストでは `api.ClientOptions.Transport` で HTTP の Transport を差し替え、`testdata/` のレスポンスを返すので、ネットワークには出ません。

### `internal/usage`

集計ロジックです（リポジトリ・ワークフロー・ランナーの OS・月ごとの合計、費用の見積もりなど）。API や I/O に依存しない純粋な関数にし、テーブル駆動テストで確かめます。

### `internal/output`

結果を表・JSON・CSV で `io.Writer` に書き出します。

### `testdata/`

テストで使う GitHub API のレスポンスのサンプル（JSON）です。`go` コマンドは `testdata` という名前のディレクトリを無視します。

## DDD のレイヤーとの対応

| DDD のレイヤー | パッケージ |
| --- | --- |
| ドメイン | `internal/usage` |
| ユースケース（アプリケーション） | `cmd/` の `run` 関数 |
| インフラストラクチャ | `internal/github` |
| プレゼンテーション | `internal/output`（と `cmd/` での cobra のフラグ解析） |

Go らしく書くために、よくある DDD の構成と変えているところ:

- **interface は使う側で定義する。** たとえば `run` 関数がテストで偽の API クライアントを使いたいなら、必要なだけの小さな interface を `internal/github` ではなく `cmd/` 側に置きます。`internal/github` は具体的な型を返します。
- **ユースケースを別パッケージにしない。** `cmd/` の `run` 関数がユースケースです。この規模で `usecase/` や `application/` を分けても、間接参照が増えるだけです。
- **リポジトリやエンティティの定型コードを作らない。** ドメインは `internal/usage` の素の構造体と関数です。

## 参考にしたもの

- [github/gh-skyline](https://github.com/github/gh-skyline): `cmd.Execute()` を呼ぶ `main.go` と、`cmd/`・`internal/github` の構成。
- [github/gh-models](https://github.com/github/gh-models): いちばん近い例。`cmd/` に cobra のコマンド、`internal/` に API のコードを置く gh 拡張です。`pkg/` もありますが、このプロジェクトでは使いません。
- [cli/cli](https://github.com/cli/cli): コマンドの `Options` 構造体と `run` 関数の書き方。
- [Organizing a Go module](https://go.dev/doc/modules/layout): `cmd/` と `internal/` についての公式ガイド。

補足: gh-skyline と gh-models は、API クライアントの interface をクライアント側のパッケージ（`internal/github`、`internal/azuremodels`）に置いています。このプロジェクトでは、上に書いたとおり使う側に置きます。
