# Releasing

Maintainer operations for a release.

## Release binaries

`make dist VERSION=<version>` writes nine files into `dist/`:

- `outpost-linux-amd64`, `outpost-linux-arm64`, `outpost-darwin-amd64`, `outpost-darwin-arm64`
- `customcode-linux-amd64`, `customcode-linux-arm64`, `customcode-darwin-amd64`, `customcode-darwin-arm64`
- `SHA256SUMS`, the SHA-256 checksum of each of the eight binaries

All eight build on one machine; no target needs its own runner. `VERSION` is the tag
without the leading `v` (tag `v0.1.0-rc.1` is version `0.1.0-rc.1`), and it is what
`customcode version` and `outpost version` print.

Every binary is built with:

```
CGO_ENABLED=0 GOOS=<os> GOARCH=<arch> GOAMD64=v1 GOARM64=v8.0 GOFLAGS=-mod=readonly \
go build -trimpath -buildvcs=false \
  -ldflags "-s -w -buildid= -X github.com/sspross/customcode-go/internal/version.Version=<version>" \
  -o dist/<binary>-<os>-<arch> ./cmd/<binary>
```

## Reproducible builds

A release binary depends on three inputs only: the source at the tagged commit, the
version, and the Go toolchain named by the `toolchain` line in `go.mod`. It does not
depend on the directory it was built in, the machine's operating system or processor,
the state of the git checkout, or the time of the build.

What keeps the other inputs out:

- `-trimpath` removes the checkout path.
- `-buildvcs=false` keeps the commit, the commit time and the dirty flag out.
- `-buildid=` empties the build id.
- `CGO_ENABLED=0` keeps the host's C toolchain out.
- `GOAMD64` and `GOARM64` are fixed, so a machine-wide Go setting cannot change the
  instruction set.
- `GOFLAGS=-mod=readonly` replaces any flags from the environment and refuses a build
  that would change `go.mod`.
- No build date is embedded.

`make verify-reproducible` checks this. It copies the source into two different
temporary directories, runs `make dist` in each with its own empty build cache, and
fails when the two `SHA256SUMS` files differ. It takes `VERSION` like `make dist`.

## Rebuilding a release

Anyone can rebuild a release and compare it with the published checksums.

Needed: `git`, `make`, `sh`, `sha256sum` (or `shasum`), and Go. Linux or macOS, amd64
or arm64, gives the same result.

1. Check out the tag:

   ```
   git clone https://github.com/sspross/customcode-go.git
   cd customcode-go
   git checkout v<version>
   ```

2. Check the Go version. `go version` must print the version of the `toolchain` line
   in `go.mod`. An older Go downloads that toolchain by itself; a newer Go is used as
   it is and gives different binaries, so then set `GOTOOLCHAIN` to the name on that
   line (for example `GOTOOLCHAIN=go1.27.4`) for the next step.

3. Build:

   ```
   make dist VERSION=<version>
   ```

4. Compare with the release. Download the release's `SHA256SUMS` into another
   directory, then:

   ```
   diff dist/SHA256SUMS <downloaded>/SHA256SUMS
   ```

   No output means every binary is bit for bit the published one. To check downloaded
   binaries against a checksum file instead, run `sha256sum -c SHA256SUMS` in their
   directory.

To inspect one binary: `go version -m dist/<file>` shows the Go version, the build
settings (`CGO_ENABLED=0`, `-trimpath=true`) and no `vcs` lines.

## Dependency licences

Dependencies may carry MIT, BSD, Apache-2.0, ISC or MPL-2.0 only. `make licenses`
checks every module the binaries link, for each of the four release platforms, and
fails on any other licence and on a module whose licence it cannot identify.

`make notices` writes `THIRD_PARTY_NOTICES`: each linked module with its version, its
licence name and the licence text, sorted by module path. The file is generated for a
release and is not checked in. `NOTICES_FILE=<path>` writes it elsewhere.
