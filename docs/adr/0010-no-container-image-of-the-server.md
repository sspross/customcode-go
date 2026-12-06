---
status: accepted
---

# No container image of the server

ADR 0001 listed three server artifacts: the install script, the plain binary and a container image of the same binary. The image carried the laptop try-out (one `docker run`, thrown away at the end) and a form for container hosts. We decided to drop the image and both forms (owner, 2026-12-06). The server is installed by the install script, the plain binary stays for manual installs, and the install script removes what it made with `--uninstall`.

The try-out was the only reason the server had a second way in, and it paid for it everywhere: a second first-run flow in the docs, a container that cannot enroll its own host, a published port and a `CUSTOMCODE_LISTEN` override that exist only inside the image, a registry package with its own visibility and attestation, a release job that rebuilds the binaries a second time, and a third part of every release rehearsal. One supported way that also removes itself is easier to follow and to keep correct than three.

## Considered Options

- **Keep the image for container hosts and drop only the try-out.** Rejected: the image, its release job and its tests would all stay for a form nobody asked for, and the docs would still explain why a container cannot enroll its host.
- **Keep the try-out on the plain binary.** Kept, as what it already was: the plain binary runs in the foreground without `sudo` and without systemd. It is documented as a form, not as a separate flow.
- **An uninstall command in the server binary.** Rejected: the binary runs as the unprivileged service user and would have to remove itself, its user and its unit as root. The install script already holds the list of what it made and already asks for `sudo`.

## Consequences

- There is no server for macOS. A Mac is a Machine, not a server host.
- A release is binaries, checksums, the install script, the SBOM and the notices. `release.yml` needs no registry permission.
- The images published for `0.1.0-rc.1` and `0.1.0-rc.2` stay in the registry as a record and get no successor.
- The install script has two modes. `--uninstall` removes the Outpost of the invoking user, the unit with its drop-ins, the binary, the system user and the data directory, after one question whose default is no.
- This replaces the last artifact of ADR 0001's "Server artifacts" consequence; the rest of ADR 0001 stands.
