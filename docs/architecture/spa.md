# SPA

- **The SPA is carried over from the first implementation and kept close to it** (`web/`). Its own rules
  travel with it and are enforced by lint, not by review: `web/biome.json` and the rules under
  `ast-grep/rules`.
- **Effects and timers live only in `web/src/spa/hooks`.** Everywhere else state is derived during
  render or changed in an event handler. An effect is where a component starts to hold a second copy
  of the truth, so the few that are needed are named hooks with tests
  (`no-effects-outside-hooks.yml`, and canary files that fail when a rule stops firing).
- **Import directions are fixed.** Only `queries` imports the API client, `api` and `lib` import nothing
  above them, and `hooks` imports neither the client nor a `workspace` module. The server's answers
  have one way into a component.
- **The browser renders verdicts and derives none.** Whether a file may be written, whether a Machine
  is fit, which Agent State a Project shows: the server answers, in the status poll or beside the row.
  Two implementations of one rule drift.
- **The API types are generated from `api/openapi.json`** (`schema.d.ts`), never written by hand.
- **A constant shared with the server is pinned by a test that reads the Go source** (a `?raw`
  import), as `file-drop.test.ts` does. A copied number would pass every test on both sides.
- **The build is embedded in the server** (`internal/web`) and nothing is loaded from another host;
  `builds.md` and `outbound.md` hold the reasons.
- **Browser end-to-end tests drive the built binary** (`web/e2e`), with a real Outpost where a test
  needs a shell. They are the stage checks of the spec, not a second unit test suite.
