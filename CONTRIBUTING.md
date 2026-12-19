# Contributing

Thanks for your interest in contributing! Issues and pull requests may be written in English or Japanese.

## Development setup

- [Go](https://go.dev/dl/), the version in `go.mod`
- [GitHub CLI](https://cli.github.com/) (`gh`)

## Build and try it locally

```sh
go build && gh extension install .
gh actions-cost
```

`gh extension install .` links this directory as an extension and runs the `gh-actions-cost` binary that `go build` produced. Run `go build` again after each change. To remove it: `gh extension remove actions-cost`.

## Tests

```sh
go vet ./...
go test ./...
```

CI runs the same commands (`test` job).

## Pull requests

- The PR title must follow [Conventional Commits](https://www.conventionalcommits.org/): `feat`, `fix`, `docs`, `refactor`, `perf`, `test`, `build`, `ci`, `chore` or `revert`, with an optional scope and `!` (for example `feat(usage): add --format csv`). The `pr-title` check enforces this.
- PRs are merged with **squash only**, so the PR title becomes the commit message on `main` and drives the changelog and version (release-please).
- Do not report security vulnerabilities in issues or PRs. See [SECURITY.md](SECURITY.md).

---

## 日本語

Issue と Pull Request は日本語で書いても構いません。

- **開発環境:** `go.mod` のバージョンの Go と GitHub CLI（`gh`）。
- **手元で試す:** `go build && gh extension install .` のあと `gh actions-cost` を実行します。変更のたびに `go build` し直してください。外すときは `gh extension remove actions-cost`。
- **テスト:** `go vet ./...` と `go test ./...`（CI の `test` ジョブと同じ）。
- **PR:** タイトルは Conventional Commits 形式にしてください（`pr-title` チェックで検査します）。マージは **squash のみ**なので、PR タイトルがそのまま `main` のコミットメッセージになり、release-please の変更履歴とバージョンに使われます。
- 脆弱性は Issue や PR に書かず、[SECURITY.md](SECURITY.md) の方法で報告してください。

## Dependencies / 依存関係

Prefer the standard library. For new dependencies, explain the benefit, maintenance activity, license, security history, transitive dependencies and binary size impact. Around 5,000 stars is a guideline. Explain exceptions such as GitHub's official go-gh client.

標準ライブラリを優先します。依存追加時は利点、保守状況、ライセンス、脆弱性への対応、間接依存、バイナリサイズへの影響を説明してください。スター約5,000件は目安です。公式の go-gh など例外には理由を添えます。
