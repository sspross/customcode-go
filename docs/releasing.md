# Releasing

Maintainer operations for a release.

## Release binaries

`make dist VERSION=<version>` writes ten files into `dist/`:

- `outpost-linux-amd64`, `outpost-linux-arm64`, `outpost-darwin-amd64`, `outpost-darwin-arm64`
- `customcode-linux-amd64`, `customcode-linux-arm64`, `customcode-darwin-amd64`, `customcode-darwin-arm64`
- `SHA256SUMS`, the SHA-256 checksum of each of the eight binaries
- `install.sh`, a copy of `scripts/install.sh`: the server install script, which the install
  command fetches from the release

`make dist` first builds the SPA (`npm ci` in `web/` when `web/node_modules` is missing,
then `vite build` into `internal/web/dist`) and embeds that build into the four server
binaries. The Outpost binaries hold no SPA.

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

The four servers also get `-tags spa,outposts`.

The `spa` build tag is what embeds `internal/web/dist`. A plain `go build` or `go test`
leaves the tag out and needs neither Node nor a built SPA; a server built that way
answers `/` with a 503 that names `make build`. `make build` and `make dist` are the
two ways to a server with its web interface.

The four Outpost builds are built first, into `internal/outpostdist/builds/` (not
checked in), and copied into `dist/`. The `outposts` build tag embeds exactly those
four files into a server. A release server therefore hands out the Outpost builds of
its own release, byte for byte the `outpost-*` files beside it, and their checksums are
in the same `SHA256SUMS`. `make build` embeds the same four builds for a development
server. A plain `go build`, `go test` or `go run` leaves the tag out; the server then
embeds four placeholder scripts from `internal/outpostdist/stub/` that print why they
are not an Outpost.

## Reproducible builds

A release binary depends on these inputs only: the source at the tagged commit, the
version, the Go toolchain named by the `toolchain` line in `go.mod`, and for the server
binaries the npm packages pinned in `web/package-lock.json`, which build the SPA. The
release workflow builds with the Node version in `web/.node-version`. It does not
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
- The SPA build is installed with `npm ci`, which takes exactly the locked packages, and
  its file names carry a hash of their content. Go embeds file names and contents only,
  no modification times.
- The Outpost builds a server embeds are produced by the same `make dist` run from the
  same inputs, so they add none.

`make verify-reproducible` checks this. It copies the source into two different
temporary directories without `node_modules` and without a built SPA, runs `make dist`
in each with its own empty build cache, and fails when the two `SHA256SUMS` files
differ. Each copy therefore runs `npm ci` and builds the SPA itself. It takes `VERSION` like `make dist`.

## Rebuilding a release

Anyone can rebuild a release and compare it with the published checksums.

Needed: `git`, `make`, `sh`, `sha256sum` (or `shasum`), Go, and Node with `npm` in the
version of `web/.node-version`. `npm ci` downloads the locked packages from the npm
registry. Linux or macOS, amd64 or arm64, gives the same result.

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

## Versions and the changelog

One [SemVer](https://semver.org/spec/v2.0.0.html) number per release, shared by the
server and the Outpost. The first release is `0.1.0`; `1.0.0` comes when the wire and
database promises are meant to hold. Releases are stable ones. A pre-release
(`0.2.0-rc.1`) is allowed and is never the latest release.

Only the latest release is supported. A fix is a new release; nothing is backported.

`CHANGELOG.md` is written by hand, in Keep a Changelog format. A change a user will
notice adds its line under `## [Unreleased]` in the commit that makes the change.
Before a release, read the section against these rules:

- Upgrade notes come first, under `### Upgrade notes`: anything a user must do or know
  before or after upgrading.
- During `0.x`, every break is named there: a change to the wire that stops an older
  Outpost from running Terminals against the new server, a setting or command that
  was renamed or removed, a change to the data directory.
- Every new outbound connection of the server or the Outpost is named, with its host
  and the feature it belongs to. `git diff v<previous> -- docs/what-leaves-your-machines.md`
  shows whether the list changed since the last release.
- A fixed vulnerability is named under `### Security`, with its advisory.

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

The tag runs the jobs of `ci.yml` again, so look at the last CI run of that commit
first: what is red there is red on the tag. The lint job can turn red with no commit
of ours. zizmor compares the version comment of a pinned action with the upstream
tags, and a pin commented `# v7` failed once upstream had tagged the same commit
`v7.1.0`. Write the exact tag in the comment.

The workflow then:

1. reads the tag's `CHANGELOG.md` section and fails when there is none or it is empty;
2. runs every job of `ci.yml` on the tagged commit;
3. runs `make dist`, `make sbom` and `make notices`;
4. attests the build provenance of the eight binaries named in `SHA256SUMS`;
5. creates the GitHub release with `scripts/publish-release.sh`.

Steps 3 to 5 run only when 1 and 2 passed, so a tag without a changelog section
publishes nothing. A tag with a hyphen in it (`v0.2.0-rc.1`) becomes a pre-release,
which GitHub never reports as the latest release.

A release has twelve files: the eight binaries, `SHA256SUMS`, `install.sh`,
`sbom.cdx.json` and `THIRD_PARTY_NOTICES`. Its text is the changelog section, unchanged.

`install.sh` is the server install script. The install command fetches it from the
latest stable release (`releases/latest/download/install.sh`), so a run pinned to
another version with `--version` is still done by the latest script. The script is
not in `SHA256SUMS`; it is the program that checks the binary against that file. It
reaches `github.com` and, through the redirect of a release download,
`release-assets.githubusercontent.com`, the two hosts `docs/what-leaves-your-machines.md`
lists for it; a test fails an address in the script on any other host. `make test.install`
runs it in throwaway containers, see `AGENTS.md`.

The checks are the slow part: the race tests take twenty to thirty minutes on a hosted
runner, so a release appears about half an hour after the tag. `make test.race` gives
each package `RACE_TEST_TIMEOUT_MINUTES`, 30 by default; at `0.1.0-rc.2` the tests of
`internal/repocheck` alone took twenty of them.

A failed run is repeated with "Re-run jobs" when its cause was outside the commit. A
tag that needs another commit is deleted and pushed again only while no release
exists for it; after that, the fix is a new version. A run that failed in the checks
has published nothing, so moving the tag is all there is to do:

```
git push --delete origin v<version>
git tag --force v<version> <fixed commit>
git push origin v<version>
```

A run that is still in its checks is cancelled first, with `gh run cancel <run id>`.
The workflow runs one release per tag at a time, so the run of the moved tag waits
until the earlier one has ended.

To rehearse the workflow, commit a section for a throwaway version such as
`0.0.0-dryrun.1` on a branch, tag that commit `v0.0.0-dryrun.1` and push the tag only.
The hyphen makes it a pre-release. Delete the release and the tag afterwards. The
tag is the first time `ci.yml` runs on a branch without a pull request, so a rehearsal
can fail in the checks before it reaches the release job.

`0.1.0-rc.1` was cut this way from a branch, before anything was on `main`. Its
release stays as the record of the first rebuild: a clean clone of the tag
on a Linux arm64 machine gave the `SHA256SUMS` that the amd64 runner published.

`0.1.0-rc.2` was cut the same way, from the branch `ticket-48`. It is the first release
a server and its Machines can run on, and the first one rehearsed as below. Its tag was
moved three times before a release existed. The first time its run was still in the
checks: the rehearsal, run on a local build meanwhile, had found a file that
`outpost uninstall` left behind. The other two followed a red race test job, and the
fault was in tests each time: test packages that wrote the server version back while a
goroutine of an ended test could still read it, and a Terminal socket test that gave up
after five seconds on a stalled runner.

## Rehearsing a release

`make test.rehearsal RELEASE=<version> FIRST=<older version>` runs a published release
the way a user meets it. Everything happens in throwaway containers; nothing is
installed on the machine that runs it. It needs Docker with privileged containers,
`gh` with access to the repository, and the Chromium of `make e2e.install`. It has
two parts, and `PARTS="fresh_box upgrade_in_place"` picks among them:

- **Fresh box.** A container that boots systemd, with a user who has `sudo`. The
  release's own `install.sh` installs the release's server and the user answers yes to
  the enrollment. A browser then opens the setup link through a forward to the box's
  loopback, which is what the printed `ssh -L` line gives a user: account, the host as
  a connected Machine, a Project, a Terminal whose shell runs as that user, "no Harness
  found" on the Machine. After that the install command is run again for a server built
  from the checkout as version `999.0.0` (`LATER`). With the Terminal still open, the
  Outpost row reads "outdated" and the Upgrade confirmation counts one running Terminal;
  when its shell exits, the released Outpost replaces itself in place, in the same
  process, and keeps the released build as `outpost.previous`.
- **Upgrade in place.** `FIRST` is installed under the same unit and data directory and
  gets a port in a systemd drop-in and an account. The install command for `RELEASE`
  must then answer on the kept port, accept the session opened before, and leave one
  copy of the older database in `backups/`. The host is enrolled afterwards and a
  Terminal opened. Without `FIRST` this part is skipped.

The boxes have no network. The release files are downloaded once with `gh` and served
inside each box by `internal/tools/releasestub`, which answers as `github.com`. That
is what lets the rehearsal run while the repository is private, when `curl` gets a 404
for every release file, and while no stable release exists, when
`releases/latest/download/install.sh` answers 404 as well. For a pre-release the
install command is therefore the pinned one, with the script taken from that release:

```
curl -fsSL https://github.com/sspross/customcode-go/releases/download/v<version>/install.sh | sh -s -- --version <version>
```

What the rehearsal does not reach, and what is checked by hand on real hardware before
`0.1.0`: the download from GitHub itself, a real Tailscale node, macOS with its
LaunchAgent, and the architecture the rehearsing machine does not have.

Do not run `make test` in the same checkout at the same time. Its dist tests run
`make dist` there with a version of their own, and both write the Outpost builds that
a server embeds into `internal/outpostdist/builds/`.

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

## No container image

A release holds no container image of the server
([ADR 0010](adr/0010-no-container-image-of-the-server.md)). `0.1.0-rc.1` and
`0.1.0-rc.2` pushed one to `ghcr.io/sspross/customcode-go`; that package stays private
and gets no newer tag.

### Attestations while the repository is private

GitHub offers attestations for a private repository on Enterprise plans only. The
attestation step of `release.yml` therefore runs only when the repository is public
(`!github.event.repository.private`) and is skipped otherwise. A release cut before
publication, such as an `-rc`, succeeds and has checksums, SBOM and notices, but no
attestation, and `gh attestation verify` finds nothing for it. The
first release tagged after the repository is public is attested with no change to
the workflow.

## Security advisories

Vulnerability reports arrive through GitHub private vulnerability reporting, as
`SECURITY.md` tells reporters; they show up under the repository's Security tab, in
"Advisories". Nothing about a report goes into an issue, a pull request or a commit
message before the fix is released.

1. Accept the report as a draft advisory, or close it with an answer.
2. Fix it in the advisory's temporary private fork, so the fix is not public early.
3. Add the line under `### Security` in `CHANGELOG.md`, merge the fix and cut a release.
4. Publish the advisory once the release exists, with the fixing version filled in as
   the patched version.

This is best effort with no deadline. Only the latest release gets the fix.

## Before the repository goes public

The repository is written as public from its first commit, and its history is
published unsquashed. This scan runs once, right before the visibility is changed,
and again before any later import of history from elsewhere.

Work in a fresh mirror clone, so every branch, tag and pull-request ref is covered:

```
git clone --mirror https://github.com/sspross/customcode-go.git scan.git
cd scan.git
```

1. Scan the full history for secrets. CI runs gitleaks over the history on every
   push; run the same version here over all refs:

   ```
   go run github.com/zricethezav/gitleaks/v8@<version in ci.yml> git --redact --no-banner --log-opts=--all .
   ```

2. List every author and committer identity. Each line must be the GitHub noreply
   address:

   ```
   git log --all --format='%an <%ae>%n%cn <%ce>' | sort -u
   ```

3. Search file contents and commit messages, at every commit, for the three private
   values: the owner's email address, the tailnet hostname and the OrbStack hostname.
   `<pattern>` is an extended regular expression joining the email address, the
   tailnet's name and the two patterns the repository test uses,
   `tail[0-9a-f]+\.ts\.net` and `\.orb\.local`:

   ```
   git log --all -i -E -G'<pattern>' --format='%H %s'
   git log --all -i -E --grep='<pattern>' --format='%H %s'
   ```

   Both must print nothing. Do not save the pattern in a file inside a checkout.

4. Search the same pattern in issues and pull requests: titles, bodies, comments and
   review comments.

   ```
   gh api --paginate 'repos/sspross/customcode-go/issues?state=all' --jq '.[] | .title, .body' | grep -i -E '<pattern>'
   gh api --paginate repos/sspross/customcode-go/issues/comments --jq '.[].body' | grep -i -E '<pattern>'
   gh api --paginate repos/sspross/customcode-go/pulls/comments --jq '.[].body' | grep -i -E '<pattern>'
   ```

   The first call covers pull requests too. An edited issue or comment keeps its
   earlier text in its edit history, which these calls do not return: when a private
   value was ever edited out, delete that revision in the edit history.

On a finding in the history, do not rewrite it in place: GitHub keeps commits that no
branch reaches, and pull-request refs keep pointing at them. Push the cleaned history
to another fresh repository, run the scan there, and make that one public. Its issues
and pull requests start empty.

With a clean scan, change the visibility, then set what a public repository needs:

- Enable private vulnerability reporting, which `SECURITY.md` and the issue chooser
  link to, and confirm it:

  ```
  gh api -X PUT repos/sspross/customcode-go/private-vulnerability-reporting
  gh api repos/sspross/customcode-go/private-vulnerability-reporting
  ```

- Keep Discussions off; issues are the only support channel.
- Keep GitHub's push block for commits that expose an email address on, in the
  account's email settings.
