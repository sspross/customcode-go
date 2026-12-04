# Builds

- **The SPA is embedded under the build tag `spa`** (`embed_spa.go`). An embed directive fails the
  compile when its directory is missing, and the directory is a Vite build that is not checked in.
  Without the tag (`embed_unbuilt.go`) the package compiles with no build, so `go build`, `go test`
  and the linters need neither Node nor a built bundle; the server then answers `/` with a 503 that
  names `make build`.
- **The four Outpost builds are embedded under the build tag `outposts`** (`embed_release.go`), for the
  same reason. Without it the server embeds four checked-in placeholders (`embed_stub.go`) that exit
  with a line saying what they are. The tagged file names the four builds one by one, so a missing one
  fails the build.
- **No placeholder is checked into a real build directory.** Vite empties its output directory, and a
  placeholder that reached a release would be served.
- **The server hands out the Outposts it was built with.** An Outpost is downloaded from the user's own
  server, never from a release host, so a Machine reaches one host and the Outpost's version is the
  server's by construction.
- **Every input of a release binary is produced by the `dist` recipe.** `make verify-reproducible`
  builds two copies of the tree that hold no built SPA and no Outpost builds, and compares the
  checksums; an input built outside the recipe would be missing from the copies.
- **The Outposts are built once** (`outpost.builds`) and copied into the release, so the file a user
  downloads from a release and the bytes inside the server are the same.
- **A build that changes nothing leaves `internal/web/dist` alone.** Every `make build`, `make dist`
  and `make image` starts with the SPA build, and a compile with the `spa` tag that ran beside one
  found the directory missing or half written. The build (`web/scripts/build.mjs`) writes into a
  directory of its own and renames it into place only when it differs from what is there; the rename
  fails when another build got there first, and the build then compares again.
- **`make build` and `make dist` hold a lock from the Outpost builds to the server compile**
  (`internal/tools/withlock`). Both write the one directory the server embeds the Outposts from, so
  two of them at once, with different versions, built servers that carried the other run's Outposts.
  The lock is an exclusive advisory file lock (`syscall.Flock`), which the kernel drops with the process: a killed build leaves
  nothing to take over.
