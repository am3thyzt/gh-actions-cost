---
name: pr
description: Prepare or update a gh-actions-cost pull request, assess its size before publishing, and register dependent PRs as a native GitHub stack.
---

# Prepare a pull request

## Check the actual diff

1. Read AGENTS.md, CONTRIBUTING.md and the PR template. Check the worktree and existing PRs. Keep unrelated edits out of the PR.
2. For an existing PR, get its base with `gh pr view --json baseRefName --jq .baseRefName`. For a new PR, use main or the immediately preceding branch in a stack. Fetch the current base and set `BASE` to its remote-tracking ref. For an unpublished parent use its local ref.
3. Review the committed changes before pushing. Each stack entry is measured against its own parent.

```sh
git log --oneline "$BASE"..HEAD
git diff --check "$BASE"...HEAD
git diff --stat "$BASE"...HEAD
git diff "$BASE"...HEAD
git diff --numstat "$BASE"...HEAD | awk '{ n += $1 + $2 } END { print n + 0 }'
```

Count additions plus deletions across all files, including tests, docs and go.sum. Review binary changes separately. GitHub PR totals determine the final label.

| Label | Changed lines |
| --- | ---: |
| size:XS | 0–49 |
| size:S | 50–100 |
| size:M | 101–300 |
| size:L | 301–600 |
| size:XL | 601–1,000 |
| size:XXL | 1,001+ |

## Discuss large changes before publishing

At 1,001 lines or more, pause before pushing or creating the PR. Tell the user the measured size and propose a native stack with each PR's purpose, base, estimated size and tests. Keep each change with its tests. If splitting would break a coherent change, explain why and suggest a review order. Ask whether to split or proceed together and wait for the decision. Recheck each resulting diff. Respect an explicit decision to keep the reviewed scope together.

## Publish and verify

- Run relevant checks. For Go changes run `go vet ./...`, `go build ./...` and `go test ./...`. Keep billing data and credentials out of diffs and PR text.
- Use Conventional Commits, the repository PR template and the actual base. Push only the feature branch. Record tests and any skipped checks.
- For dependent PRs, check existing membership first. Set `repo` to the owner/repository slug. Set `parent` and `child` to PR numbers in bottom-to-top order and `stack` to the stack number when known. Run only the applicable registration command.

```sh
gh api "repos/$repo/stacks?pull_request=$parent"
# New stack with two open PRs
gh api -X POST "repos/$repo/stacks" -F "pull_requests[]=$parent" -F "pull_requests[]=$child"
# Alternatively append only the new top PR to the existing stack
gh api -X POST "repos/$repo/stacks/$stack/add" -F "pull_requests[]=$child"
```

- Verify native membership and order with `gh api "repos/$repo/stacks/$stack" --jq '.pull_requests[].number'`. A base branch alone does not establish membership. Report any registration failure.
- Check `gh pr checks`, the actual base and head, and the size label once the workflow is active. Share the PR link and status. Size alone never blocks CI. Do not merge without a request.
