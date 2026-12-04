# customcode

A self-hosted web workspace for coding agents on your own Machines, written in Go. Two binaries: the server (`cmd/customcode`) and the Outpost (`cmd/outpost`), which runs on each Machine, dials home over one outbound WebSocket and owns that Machine's PTYs. Shells never run on the server.

## Read first

- `docs/spec.md`: what is being built. Read the section your ticket names.
- `docs/adr/`: decisions with a rejected alternative. Read the ones touching your area.
- `docs/agents/issue-tracker.md`: before any `gh issue` call.
- `docs/agents/triage-labels.md`: before labelling an issue.
- `docs/agents/domain.md`: the domain vocabulary and how to treat an ADR conflict.
- `docs/design/design-notes.md` and `docs/design/design-system.md`: before changing the UI. Visual guidance, not a contract: implement the intent and record a material departure in `design-notes.md`.

## Guardrails

Run before declaring work complete; all green:

- `make test`: `test.go` and `test.web` (vitest). Needs `make`, `go`, `git`, `node` and `npm` on `PATH` and a git checkout.
- `make lint`: `lint.go` (golangci-lint, the comment ban, `go mod tidy -diff`, govulncheck), `lint.web` (ast-grep rule tests and scan, the `ast-grep-ignore` ban, biome, the effect ban canaries, `tsc`) and `lint.shell` (shellcheck over the install script and `scripts/*.sh`; it runs from a pinned container image when `shellcheck` is not installed).
- `make format`: apply formatting, Go and SPA.
- `make web.install` runs `npm ci` in `web/`; a target that needs `web/node_modules` runs it once when the directory is missing. `make web.build` writes the bundle to `internal/web/dist`, `make web.dev` runs Vite.
- `make build` and `make dist` build the SPA first and embed it with the build tag `spa`. `go build`, `go test` and the linters run without the tag and need no built SPA: the server then holds `web.Unbuilt()`, answers `/` with a 503 naming `make build` and renders the login and setup pages without a stylesheet. A test that needs a build loads a fixture with `web.Load(fstest.MapFS{...})` and passes it as `httpserver.Dependencies.Web`; `internal/repocheck/spa_binary_test.go` drives the real `make build` binary.
- `make test.e2e`: the browser end-to-end tests (`@playwright/test`, Chromium) against the `make build` binary; its own CI job, not part of `make test`. It builds first and installs the browser when missing. `make test.e2e E2E_ARGS="--headed"` passes arguments to Playwright; traces of failed tests land in `web/e2e-results/`. **A stage check is one new file `web/e2e/<name>.spec.ts`** that imports `test` and `expect` from `./support/test`: the `server` fixture is the built binary on a free port with a temporary data directory and no `CUSTOMCODE_*` variable, `startServer(options)` starts another on the same data directory, and every test fails when a request leaves the server's origin or a page throws.
- `make test.install`: runs the server install script (`scripts/install.sh`) for real in throwaway containers that boot systemd (`scripts/install-test/`), against `internal/tools/releasestub` answering as the release host over https; needs Docker with privileged containers and is not part of `make test`. `RELEASES_DIR=<dir with v0.1.0, v0.2.0, v0.3.0-rc.1 from make dist>` skips the three builds, `SHOW_OUTPUT=1` prints what the script printed, `SCENARIOS=<name>` runs one. The script's branches are also tested with stand-ins on `PATH` in `internal/repocheck/install_script_test.go`, which runs with `make test`.
- `make docs`: regenerate the generated blocks in `docs/` after changing their source; a test fails when a page is stale.
- `make schema`: regenerate `web/src/spa/api/schema.d.ts` and `internal/api/types.gen.go` from `api/openapi.json`. `make schema.check` (part of `make lint`) fails when either file differs from what the document generates.

A change a user will notice gets a line under `## [Unreleased]` in `CHANGELOG.md`, upgrade notes first. `make release-notes VERSION=<version>` prints a version's section; `docs/releasing.md` describes cutting a release.

A red check is fixed at its cause: keep every test, keep every hook (`--no-verify` stays unused).

## Architecture rules

- All Go code lives under `cmd/` and `internal/`. `internal/repocheck` holds the tests over the repository itself that enforce the rules below.
- **The Outpost links no server code.** Every new server-only package is added to `serverOnlyPackages` in `internal/repocheck/outpost_dependencies_test.go`. Packages both binaries link (`wire`, `harness`, `outbound`, `agentstate`, `osc7501`, `configpath`, `safename`, `outpostpath`) stay on the standard library.
- **A new CLI command** is one new file in `internal/servercli` or `internal/outpostcli` plus one line in that package's `commands.go`. `cmd/*/main.go` and `internal/cli` stay unchanged.
- **A new wire message** is three new files in `internal/wire`: `<type>.go`, `<type>_test.go` and `testdata/<type>.json`. Copy an existing message.
- **A schema change** is one new file `internal/store/migrations/<YYYYMMDDHHMM>_<lower_snake_name>.sql`, stamped with the UTC minute of its creation (`date -u +%Y%m%d%H%M`): plain SQL, `STRICT` tables, the runner owns the transaction. A merged migration is never edited or renamed. `internal/store` is the only importer of the SQLite driver.
- **A route behind the login is wrapped by `internal/account`**: `account.RequireSession(store, handler)` for `/api/` and browser WebSockets (401 without a session, 403 for an unsafe method without the `X-CSRFToken` header), `account.RequireSessionForPage(store, handler)` for a page (redirect to the login page, sets the `csrftoken` cookie). A route a Machine calls with its own credential stays unwrapped.
- **A server-rendered page** is an `.html` file of `{{define "title"}}`, `{{define "head"}}` and `{{define "body"}}` blocks over `internal/web/base.html`, built with `dependencies.Web.MustPage(blocks)`; it links the SPA's stylesheet, and Tailwind reads the classes of every `internal/**/*.html`. `internal/web` serves the build under `/static/` (Vite's `base`); `internal/webroutes` registers `/` and `/static/`.
- **Every outbound connection goes through `internal/outbound`**: `outbound.NewGate(...)`, then `gate.HTTPClient()` or `gate.DialContext(...)`. A new destination is one row in `outbound.Connections` plus `make docs`. A WebSocket dial always passes `gate.HTTPClient()`, because the library otherwise falls back to the default client unseen by the check.
- **`api/openapi.json` is the API contract**, edited by hand; the SPA's types and the Go types in `internal/api` are generated from it and never edited. A new or changed endpoint is: the document, `make schema`, the route, and its line deleted from `api/pending-operations.txt` (the operations no route serves yet). A test fails a route under `/api/` the document lacks and an operation that is neither served nor pending. A route pattern is the document's method and path verbatim, parameter names included.
- **A feature's part of the Inspector status poll** (`GET /api/status`) is one new file in the feature package: `func init() { statuspoll.Register(func(dependencies httpserver.Dependencies) statuspoll.Contributor { ... }) }`, where the contributor fills its own fields of the `api.StatusOut` it is handed. `internal/statuspoll` stays unchanged. A test in another package builds its answers with `internal/apitest` (`NewServer`, `LogIn`, `Get`) and checks them with `apitest.AssertFitsDocument`.
- **The hub (`internal/outposthub`) holds the connected Machines and dispatches what they send through a registry; it never grows a per-feature case.** A feature registers its handlers on `dependencies.Hub` inside the route set of its own `routes.go`: `outposthub.Handle(dependencies.Hub, func(ctx context.Context, connection *outposthub.Connection, message wire.Exit) error { ... })`, one handler per message type (a second one panics), plus `HandleFrames` for binary frames and `OnConnect` / `OnDisconnect`. It reaches a Machine with `dependencies.Hub.Connection(machineID)` and `connection.Send` / `SendFrame`. `internal/outpostsocket` is only the route and the credential lookup. A test drives the server with `internal/fakeoutpost`.
- **A bulk transfer to a Machine is a request the Outpost starts**, never bytes on the socket: the server announces it in a control message that carries a path under `/outpost/`, the Outpost fetches it with `client.Fetch(ctx, path)` (the active endpoint, the outbound gate, `Authorization: Bearer <credential>`), and the route stays unwrapped and looks the Machine up by that credential. `internal/filedrop` and `internal/outpostdrop` are the two halves of Drop.
- **A Terminal's live half is its runtime (`internal/terminal`)**: scrollback, viewers, coalescing and backpressure, one per Terminal id in `dependencies.Terminals`. The runtime reaches a shell only through `terminal.RemotePTY` and imports neither the hub nor the store. `internal/terminalsocket` is the browser socket (`/ws/terminal/{terminal_id}/`), the `RemotePTY` over a hub connection and the handlers that feed a runtime what its Machine sends; only the Machine a Terminal was spawned on can feed it. Deleting a Terminal row closes its runtime with `dependencies.Terminals.Close(terminalID)`.
- **A generated docs page** is one new file in `internal/docgen` that registers itself; `main.go` stays unchanged. Prose outside a page's markers is hand-written.
- **The SPA lives in `web/`** (React, Vite; Node version in `web/.node-version`); its lint rules are `web/biome.json` and `ast-grep/rules/`, run from the repository root through `sgconfig.yml`. Effects and timers live only in `web/src/spa/hooks/`. A constant the SPA shares with the server is pinned by an SPA test that reads the Go source (`?raw` import), as `web/src/spa/workspace/file-drop.test.ts` does.
- **The server embeds the four Outpost builds** in `internal/outpostdist`: placeholders from `stub/` by default, the real builds only under the build tag `outposts`, which `make build` and `make dist` set after `make outpost.builds` built them into `internal/outpostdist/builds/`. A new input of a release binary goes into the `dist` recipe. The Outpost's path on a Machine is read from `internal/outpostpath`.
- **The browser loads nothing from another host.** A test scans the built bundle and the server-rendered pages: a URL of another host in a stylesheet, or handed to a loader in a script, fails. A new link the user clicks or a command the user copies is one row in `URLsTheBrowserNeverLoads` (`internal/repocheck/third_party_requests.go`).
- **Harness facts are read from `internal/harness`**: a spawn variable, a Config Dir path or a login filename typed as a literal elsewhere fails a test.
- **The Config Dir store is one instance per server**: `dependencies.Config` (`*configstore.Store`, built by `httpserver.NewConfigStore`, which sets the settings guard). Its change hook and its content guard live on the instance, so a feature takes that one and never builds its own with `configstore.New`. `internal/rucksack` is its REST face.
- **The files customcode ships into the Config Dir live in `internal/agentconfig/tree/<section>/`**, embedded in the server. A file there is either inside a deploy-owned unit (`harness.DeployOwnedUnits()`, rewritten in the store at every start) or one of its Harness's `SeededFiles` (written once per database, marker table `seeded_harness`); anything else fails the load. The reporter command a seeded `statusLine` names is `outpostpath.ReporterCommand(harnessKey)`.
- A store-touching server command takes the data directory through `addDataDirFlag` (`--data-dir` / `CUSTOMCODE_DATA_DIR`, no default).

## Conventions

- **The repository is public from commit one.** Code, tests, docs, commit messages, issues and pull requests hold no private hostname, email address, secret or absolute home path. Hosts are `customcode.example.com` and `*.example`; fixture Machines are `server`, `laptop`, `vm`.
- **Code carries no comments**, in Go, TypeScript and TSX, tests included. A reason goes into a name, a test that fails when the reason is violated, `GLOSSARY.md`, `docs/architecture/` or an ADR. Allowed in Go: `//go:<name> ...` directives, `//nolint:<linter> // <reason>` in exactly that form, and the `// Code generated ... DO NOT EDIT.` header as the first line of a generated file.
- Tests live in the external `_test` package and compare against typed-out expected values.
- Units go into names: `timeoutSeconds`, `maxSizeMB`.
- Errors are wrapped with `%w`. Outside tests, commands and requests carry a context (`exec.CommandContext`).
- Settings are flags and `CUSTOMCODE_*` environment variables.
- Libraries are decided: `net/http` ServeMux, `github.com/coder/websocket`, `github.com/creack/pty`, `modernc.org/sqlite`. Another dependency needs a reason the standard library cannot meet.
- The repository holds no Python. Browser end-to-end tests are `@playwright/test` in TypeScript.
- New GitHub Actions are pinned by commit SHA.
- Commits are small, in English, in plain technical wording.
