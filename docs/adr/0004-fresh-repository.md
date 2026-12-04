---
status: accepted
---

# Start a fresh repository instead of publishing the existing history

The Python version of customcode lives in a private repository whose history, issues and pull requests were written with no reader but the maintainer in mind, so they contain private hostnames and an email address. We decided that the public version starts in a fresh repository, `sspross/customcode-go`, with the Go module path `github.com/sspross/customcode-go`. The Python repository keeps its name `sspross/customcode`, stays private for good and is archived once the rebuild is done. None of its commits are published.

The fresh repository is private from the start of the rebuild and turns public when the rebuild is finished. The rebuild's commits are the public history, unsquashed. Code carried over from the Python repository (the SPA, the deploy-owned files, the docs) enters as plain new commits.

## Considered Options

- **Publish the existing history.** Rejected: it holds private values in commits, messages, issues and pull requests.
- **Rewrite the history in place.** Rejected: old commits stay reachable through pull-request refs after a rewrite. A fresh repository avoids that, at the cost of losing the old issues and pull requests.
- **Give the fresh repository the name `sspross/customcode` and rename the Python repository first.** This was the first reading, with the rename done before the rebuild so that the module path and the install URLs would never change. It does not hold: the fresh repository is `sspross/customcode-go` and the Python repository is not renamed.
- **Squash the rebuild into one commit at publication.** Rejected: the rebuild history is the public history.
- **Migrate the issues.** Rejected: the spec and anything else worth keeping is copied into the fresh repository as files, and a still-relevant open issue is filed again by hand.

## Consequences

- The repository is treated as public from commit one: no private hostname, no email address and no secret in a commit, a commit message, an issue or pull-request text. Pull-request refs and descriptions become public with the flip.
- Hosts in docs, examples and tests are `customcode.example.com` and `*.example`. Fixture Machines are `server`, `laptop` and `vm`. A CI test fails on the patterns of the private hostnames anywhere in the repository.
- Commits carry the maintainer's name with the GitHub noreply address. `user.email` is set on every Machine that commits, and GitHub's push block for exposed email addresses is on.
- Before the flip, a secret scanner runs over the full history, and commits, messages, issues and pull requests are searched for the maintainer's email address and the private hostnames. On a finding, the cleaned history is pushed to another fresh repository.
- The rebuild's tickets live in the fresh repository's issues and are written knowing they become public.
- The module path and every install URL carry the `-go` name.
