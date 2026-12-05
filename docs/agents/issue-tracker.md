# Issue tracker: GitHub

Issues and specs live as GitHub issues on `sspross/customcode-go`. Use the `gh` CLI; inside a clone it infers the repository.

Everything written there becomes public with the repository: no private hostname, no email address, no secret in an issue, a comment or a pull-request text.

## Operations

- **Create**: `gh issue create --title "..." --body "..."`, with a heredoc for a multi-line body.
- **Read**: `gh issue view <number> --json number,title,body,labels,comments`. The plain `gh issue view <number>` fails on this repository with a Projects (classic) error; always pass `--json`.
- **List**: `gh issue list --state open --json number,title,labels` with `--label` filters as needed.
- **Sub-issue**: `gh issue create --parent <parent> ...`, or `gh issue edit <parent> --add-sub-issue <child>`.
- **Blocking**: GitHub's native issue dependencies. `gh issue create --blocked-by <n>,<n> ...` or `gh issue edit <child> --add-blocked-by <blocker>`. A ticket is unblocked when every blocker is closed.
- **Count open blockers**: `gh api repos/sspross/customcode-go/issues/<n> --jq .issue_dependencies_summary.blocked_by` (0 means startable).
- **Comment**: `gh issue comment <number> --body "..."`.
- **Labels**: `gh issue edit <number> --add-label "..."` / `--remove-label "..."`.
- **Close**: comment the explanation first, then `gh issue close <number>`.

## Ticket titles

A ticket of the rebuild carries a prefix such as `3.4` in its title, and ticket texts name each other by that prefix. Find the issue number with `gh issue list --search "3.4 in:title" --state all --json number,title`.

## Pull requests

Outside pull requests are not a triage surface. Issues and pull requests share one number space: resolve a bare `#42` with `gh pr view 42 --json title,body` and fall back to the issue.

## When a skill says

- "publish to the issue tracker": create a GitHub issue.
- "fetch the relevant ticket": read it as in **Read** above.
