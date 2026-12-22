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

CI runs the same commands (`test` job). The `govulncheck` workflow also checks for known vulnerabilities in reachable code on every PR, on `main` and weekly:

```sh
go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...
```

Use synthetic fixtures for billing, including fractional storage, fully discounted public runs, missing repositories and budgets above or below net cost. Keep real reports, screenshots, private repository names, credentials and account details out of tests, commits, issues and pull requests.

## Pull requests

The [size workflow](.github/workflows/pr-size.yml) labels each PR using additions plus deletions against its own base, including tests, docs and go.sum. At 1,001 lines the [PR skill](.agents/skills/pr/SKILL.md) asks about splitting into a native stack. The label is advisory. The workflow never comments or fails a PR for its size.

- The PR title must follow [Conventional Commits](https://www.conventionalcommits.org/): `feat`, `fix`, `docs`, `refactor`, `perf`, `test`, `build`, `ci`, `chore` or `revert`, with an optional scope and `!` (for example `feat(usage): add --format csv`). The `pr-title` check enforces this.
- PRs are merged with **squash only**, so the PR title becomes the commit message on `main` and drives the changelog and version (release-please).
- Do not report security vulnerabilities in issues or PRs. See [SECURITY.md](SECURITY.md).

---

## 日本語

PR ごとに比較先との差分（追加行数＋削除行数）でサイズラベルを自動更新します。テスト、文書、go.sum も含みます。1,001 行以上の場合は PR 作成前にスキルが分割案を提示して判断を待ちます。CI はサイズを理由にコメントやマージ制限を行いません。

Issue と Pull Request は日本語で書いても構いません。

- **開発環境:** `go.mod` のバージョンの Go と GitHub CLI（`gh`）。
- **手元で試す:** `go build && gh extension install .` のあと `gh actions-cost` を実行します。変更のたびに `go build` し直してください。外すときは `gh extension remove actions-cost`。
- **テスト:** `go vet ./...` と `go test ./...`（CI の `test` ジョブと同じ）。CI の `govulncheck` ワークフローは、PR ごと、`main`、毎週、実際に呼ばれるコードの既知の脆弱性を `go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...` で調べます。
- **課金テスト:** 小数のストレージ量、全額割引の公開実行、リポジトリ名の欠損、割引後利用額を上回る予算と下回る予算には架空のデータを使います。実レポート、画面画像、非公開リポジトリ名、認証情報、アカウント情報をテストやコミット、Issue、PR に含めません。
- **PR:** タイトルは Conventional Commits 形式にしてください（`pr-title` チェックで検査します）。マージは **squash のみ**なので、PR タイトルがそのまま `main` のコミットメッセージになり、release-please の変更履歴とバージョンに使われます。
- 脆弱性は Issue や PR に書かず、[SECURITY.md](SECURITY.md) の方法で報告してください。

## Dependencies / 依存関係

Prefer the standard library. For new dependencies, explain the benefit, maintenance activity, license, security history, transitive dependencies and binary size impact. Around 5,000 stars is a guideline. Explain exceptions such as GitHub's official go-gh client.

`gh actions-cost licenses` prints the license texts of all linked modules. If a dependency change makes `TestThirdPartyLicenses` fail, regenerate the file and review the diff for new license terms:

```sh
go test ./cmd -run TestThirdPartyLicenses -update
```

標準ライブラリを優先します。依存追加時は利点、保守状況、ライセンス、脆弱性への対応、間接依存、バイナリサイズへの影響を説明してください。スター約5,000件は目安です。公式の go-gh など例外には理由を添えます。依存の変更で `TestThirdPartyLicenses` が失敗したら、上のコマンドで一覧を作り直し、新しいライセンス条件がないか差分を確認してください。
