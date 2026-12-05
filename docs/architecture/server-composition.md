# Server composition

The server is assembled from registries. A feature adds itself; no central file lists the features.

- **Routes.** A feature's `routes.go` calls `httpserver.Register` from `init`, and one file in
  `internal/servercli` holding only the blank import links the package into the binary. Adding a feature
  touches no file another feature touches, so two features built side by side never conflict. The cost
  is that an unlinked package is silently absent; `route_registry_test.go` fails a package that imports
  the registry and is not linked.
- **The status poll.** The Inspector reads one answer (`statuspoll.Path`), not one per feature: one
  request, one moment in time. Each feature registers a `statuspoll.Source` and fills only its own
  fields of `api.StatusOut`. An error from one contributor fails the whole poll: the browser keeps
  its last answer instead of rendering one with a part missing.
- **A source or a route set only captures its dependencies.** The route listing
  (`httpserver.RegisteredPatterns`) calls both with no store behind them, so that the API contract
  test can compare the served routes with `api/openapi.json` without a database.
- **Shared instances travel in `httpserver.Dependencies`.** The hub, the Terminal runtimes, the terminal
  tokens, the Config Dir store and the gated HTTP client exist once per server. The Config Dir store
  carries its change hook and its content guard on the instance, so a second instance would save
  without reconciling the Machines and without the settings guard.
- **A REST face reads and refuses through one package** (`internal/restrequest`): the path and query
  ids, the body read field by field with every finding answered at once, and `restrequest.Refusal`, an
  error that carries its status and sentence out of a transaction to `restrequest.WriteFailure`. The
  wire of a refused request is part of the API contract, and three copies of it had already drifted in
  how a finding's location is typed. A feature keeps only the fields that are its own. A transaction is
  `Store.InTransaction` in `internal/store`, so a package that speaks no HTTP uses the same one.
- **The API document is written by hand and the types are generated from it** (`internal/openapi`), for
  the SPA and for Go. A generator in the repository was chosen over a library because generated code
  must pass the comment ban and the server should link no runtime package for it.
- **CLI commands, wire messages, generated docs pages and migrations** follow the same shape: one new
  file that registers itself or is found by its name.
