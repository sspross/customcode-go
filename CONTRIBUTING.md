# Contributing

customcode has one maintainer, who builds it for daily use. Everything here is best
effort.

## Issues

Issues are welcome: bug reports and feature requests, through the forms under
[New issue](https://github.com/sspross/customcode-go/issues/new/choose). GitHub issues
are the only support channel. There is no chat and there are no Discussions.

The issue tracker is public. Leave private hostnames, email addresses and secrets out
of an issue; replace a hostname with `customcode.example.com`.

A vulnerability is not reported in an issue. See [SECURITY.md](SECURITY.md).

## Pull requests

Outside pull requests are not a priority. One that arrives without an issue in which
the change was agreed first may be closed without review. Open an issue before writing
code.

There is no CLA. A contribution is made under the repository's licence, as section 5
of the [Apache License 2.0](LICENSE) states.

## Building and testing

Needed on `PATH`: `git`, `make`, Go and Node with `npm`. The Go version is the
`toolchain` line in `go.mod`; an older Go downloads it by itself. The Node version is
in `web/.node-version`.

| Command | Does |
| --- | --- |
| `make build` | builds `bin/customcode` and `bin/outpost` |
| `make test` | runs the Go tests and the SPA tests |
| `make lint` | runs the static checks for Go, the SPA, the shell scripts and the workflows; the workflow audit needs `GH_TOKEN` or a `gh` login |
| `make format` | applies formatting |
| `make docs` | regenerates the generated blocks in `docs/` |
| `make schema` | regenerates the SPA and Go API types from `api/openapi.json` |
| `make licenses` | checks the dependency licences |

`make test` and `make lint` must pass before a change is merged; CI runs both, plus
the release build and the licence check. The first run of a target that needs the SPA's
packages installs them with `npm ci`.

A change a user will notice gets a line under `## [Unreleased]` in
[CHANGELOG.md](CHANGELOG.md).

The repository's own rules for code (no comments, where a new command or migration
goes) are in [AGENTS.md](AGENTS.md).

## Dependency licences

A dependency may carry MIT, BSD, Apache-2.0, ISC or MPL-2.0 only. GPL, LGPL and AGPL
are refused, and so is a dependency whose licence cannot be identified. `make licenses`
checks it, and CI fails on a violation.

## Outbound connections

customcode publishes every connection its server and its Outpost open, in
[docs/what-leaves-your-machines.md](docs/what-leaves-your-machines.md). A change that
adds a connection must:

1. open it through `internal/outbound`, the only place that hands out an HTTP client
   or a dialer;
2. add its row to the list in that package and run `make docs`, which rewrites the
   table on the page;
3. name the new connection in `CHANGELOG.md`.

A test fails when the list and the page differ. A connection to the project itself
(analytics, crash reports, an update check) is not accepted.
