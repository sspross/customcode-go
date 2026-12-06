---
status: accepted
---

# Rewrite the server and the Outpost in Go for public distribution

customcode is to be installable by a stranger with one command on the server and one per Machine, and the stranger must be able to verify what they install. We decided to rewrite both the server and the Outpost in Go and to ship them as two binaries: a server binary with the SPA and SQLite inside, which also carries and serves the Outpost builds for Linux and macOS on amd64 and arm64, and a small Outpost binary. Rewrite cost was explicitly not a criterion (owner, 2026-12-04); the options were judged on ease of use for a stranger and on trust only.

## Considered Options

- **Keep Django and ship a Docker image.** Also one command, but only where Docker exists. The stranger trusts an image holding 45 PyPI and 107 Debian packages and a daemon that runs as root unless rootless. Rejected.
- **Rewrite the Outpost only.** Gives the whole Machine-side gain, but leaves the server as above and needs two release toolchains. Rejected.
- **Rust instead of Go.** Fits the load. Rejected because Go documents bit-for-bit reproducible builds without cgo and has a cgo-free SQLite, so all four targets build from one runner; neither was verified for Rust.
- **One binary for both roles.** Rejected: everything the server links would also sit on every Machine, the place a stranger checks hardest.

## Consequences

- The Outpost stops being one readable script. Trust moves to a checksums file that the install script checks, a GitHub build attestation, reproducible builds with a documented rebuild recipe, and an SBOM. There is no GPG or cosign key to guard.
- A Machine needs no Python and no download from outside the user's own server. The Telemetry reporters therefore become a subcommand of the Outpost binary instead of a `statusline.py` in the Config Dir.
- No Go library matching the WeasyPrint render was found, so the Markdown-to-PDF render of a Parcel must change or be cut.
- Server artifacts: an install script that verifies the checksum and sets up a systemd service, the plain release binary, and a container image of the same binary. The container image was dropped later: [ADR 0010](0010-no-container-image-of-the-server.md). No deb, rpm or Homebrew package in the first public version.
