# AGENTS.md

Guidance for AI coding agents working in this repository. For humans, see [CONTRIBUTING.md](CONTRIBUTING.md).

## Project

`gh-actions-cost`: a Go GitHub CLI extension that measures GitHub Actions usage (minutes and cost) for a personal account. The CLI flags, local settings, the GitHub API client, JSON/CSV exports, the terminal UI and the loopback web dashboard exist. Treat features in the README as **Planned** unless the code exists.

## Layout

See [docs/en/architecture.md](docs/en/architecture.md). In short:

- `main.go` (root): only calls `cmd.Execute()`. Keep it at the root; gh-extension-precompile builds the root.
- `cmd/`: Cobra commands and explicit flag overrides → `Options` → `run`.
- `internal/config`: optional local JSON settings using the standard library. Only explicit configuration commands write settings.
- Check [arch_test.go](arch_test.go) before adding a package or import. Review any new dependency direction and update the allowlist and both architecture guides together. Run `go test . -run TestArchitecture`.
- Target three direct dependencies (go-gh, Cobra, Bubble Tea). See [decisions](docs/en/decisions.md).
- `internal/github` (API via go-gh), `internal/usage` (pure aggregation), `internal/output` (json/csv).
- `internal/tui` and `internal/web` share the same report loader and the `internal/i18n` translations.
- `testdata/`: sample API responses. No `pkg/`.

## Billing verification

Use the [billing-verification skill](.agents/skills/billing-verification/SKILL.md) for billing access checks, reconciliation and billing evidence updates. Keep tests and CI synthetic.

## Commands

```sh
go vet ./...
go build ./...
go test ./...
go build && gh extension install .   # try it locally
```

CI (`test` job) runs `go vet`, `go build` and `go test`. The `govulncheck` workflow checks reachable code for known vulnerabilities. Keep both passing.

## Rules

- **English first.** Code comments, docs and templates are written in English; Go comments follow Go doc comment style. When a document needs Japanese, put it in `docs/ja/` (mirroring `docs/en/`) or in a short Japanese section of the same file.
- **Conventional Commits** for commit messages and PR titles: `feat`, `fix`, `docs`, `refactor`, `perf`, `test`, `build`, `ci`, `chore`, `revert`; optional scope and `!`. The `pr-title` check enforces this.
- **Never push directly to `main`.** Work on a branch and open a PR. PRs are squash-merged.
- **GitHub Actions:**
  - Pin every action to a full 40-character commit SHA with the version in a comment, for example `uses: actions/checkout@<sha> # v7.0.1`. Look up the SHA from the action's tags.
  - Only GitHub-owned actions, `googleapis/release-please-action` and `cli/gh-extension-precompile` are allowed.
  - Default workflow permissions are read-only; grant the minimum `permissions` per workflow or job.
  - Pass untrusted values such as PR titles through `env`, never `${{ }}` inside `run`.
- Do not change repository settings or rulesets.

## Pull request preparation

Use the [PR skill](.agents/skills/pr/SKILL.md) before publishing. At 1,001 changed lines or more, discuss a native stack with the user before proceeding.
