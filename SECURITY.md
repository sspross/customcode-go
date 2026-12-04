# Security

## Supported version

Only the latest release is supported. A fix comes as a new release; older versions get
no backports.

## Reporting a vulnerability

Report through GitHub private vulnerability reporting:
[Report a vulnerability](https://github.com/sspross/customcode-go/security/advisories/new),
also reachable from the repository's Security tab. Do not open a public issue for it.
There is no email address for reports.

The project has one maintainer. Reports are handled on best effort, with no deadline
and no bounty. A confirmed vulnerability is published as a GitHub security advisory
together with the release that fixes it.

## Threat model

- customcode is built for one developer and one account. It has no second user and no
  permissions.
- The server is meant to be reachable on a private network only. Exposing it to the
  public internet is not supported and not designed for: there are no passkeys, no
  2FA and no rate limits.
- The account is the whole boundary. Whoever holds it gets a shell on every enrolled
  Machine, with the rights of the user the Outpost runs as there.
- A Machine dials out to the server and the server never dials a Machine. A Machine
  trusts the server it was enrolled with, including the Outpost binary that server
  hands out.
- Out of scope: someone who already has a shell on the server's host or on a Machine,
  and the Harness CLIs, which are third-party programs with their own connections.

## Verifying a release

A release holds the binaries of the server and the Outpost, `SHA256SUMS`,
`sbom.cdx.json` and `THIRD_PARTY_NOTICES`. No GPG or cosign key exists; a release is
checked in these four ways.

- **Checksum.** Download `SHA256SUMS` next to the binaries and run
  `sha256sum --ignore-missing -c SHA256SUMS` (on macOS
  `shasum -a 256 --ignore-missing -c SHA256SUMS`).
- **Build attestation.** `gh attestation verify <file> --repo sspross/customcode-go`
  confirms that the file was built by this repository's release workflow at the
  tagged commit. See [Attestation](docs/releasing.md#attestation).
- **SBOM.** `sbom.cdx.json` is a CycloneDX document of what the release was built
  from. See [SBOM](docs/releasing.md#sbom).
- **Rebuild.** The binaries are reproducible. Build the tag yourself and compare the
  checksums: [Rebuilding a release](docs/releasing.md#rebuilding-a-release).
