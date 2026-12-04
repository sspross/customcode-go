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

## Cutting a release

A release is a pushed tag `v<version>`. The tag starts `.github/workflows/release.yml`;
nothing is published by hand.

1. In `CHANGELOG.md`, rename `## [Unreleased]` to `## [<version>] - <YYYY-MM-DD>` and
   put a new, empty `## [Unreleased]` above it. Upgrade notes come first in the
   section. A pre-release (`0.2.0-rc.1`) has a section of its own.
2. Check what the release text will be: `make release-notes VERSION=<version>`.
3. Merge that to `main`, then tag the merged commit and push the tag:

   ```
   git tag v<version>
   git push origin v<version>
   ```

The workflow then:

1. reads the tag's `CHANGELOG.md` section and fails when there is none or it is empty;
2. runs every job of `ci.yml` on the tagged commit;
3. runs `make dist`, `make sbom` and `make notices`;
4. attests the build provenance of the eight binaries named in `SHA256SUMS`;
5. creates the GitHub release with `scripts/publish-release.sh`.

Steps 3 to 5 run only when 1 and 2 passed, so a tag without a changelog section
publishes nothing. A tag with a hyphen in it (`v0.2.0-rc.1`) becomes a pre-release,
which GitHub never reports as the latest release.

A release has eleven files: the eight binaries, `SHA256SUMS`, `sbom.cdx.json` and
`THIRD_PARTY_NOTICES`. Its text is the changelog section, unchanged.

A failed run is repeated with "Re-run jobs" once its cause is fixed on the tag's
commit. A tag that needs another commit is deleted and pushed again only while no
release exists for it; after that, the fix is a new version.

To rehearse the workflow, commit a section for a throwaway version such as
`0.0.0-dryrun.1` on a branch, tag that commit `v0.0.0-dryrun.1` and push the tag only.
The hyphen makes it a pre-release. Delete the release and the tag afterwards.

## Attestation

Every release binary carries a GitHub build provenance attestation: a signed statement
that the file with this SHA-256 digest was built by `release.yml` of this repository at
the tagged commit. No GPG or cosign key exists. To check a downloaded binary:

```
gh attestation verify customcode-linux-amd64 --repo sspross/customcode-go
```

GitHub offers attestations for public repositories on every plan and for private
repositories only on GitHub Enterprise Cloud.

## SBOM

`make sbom` writes `sbom.cdx.json` (`SBOM_FILE=<path>` writes it elsewhere): a
CycloneDX document listing the Go modules the repository builds from, with versions,
hashes and detected licences, and the Go standard library with the toolchain version.
It carries no timestamp and no serial number, so two runs on one commit give the same
file. The file is generated for a release and is not checked in.
