# customcode

**Many machines, one setup.**

![The Rucksack: a config file is edited and saved, and two Machines show the new state](docs/assets/rucksack.gif)

customcode is a self-hosted web app that runs your coding agents in real terminals on
all your machines, and carries one setup (config, skills, env variables) to every one of
them. The agents are the real CLIs, unwrapped, in terminals that keep running when you
close the tab. You work from any browser on your private network, with nothing to
install on the device you work from.

## Quick start

### Try it

One command, the same on macOS and Linux. It needs Docker and nothing else:

```
docker run --name customcode --volume customcode-data:/var/lib/customcode --publish 127.0.0.1:8000:8000 ghcr.io/sspross/customcode-go:latest
```

The log prints a setup link: open it and pick a username and a password. To enroll the
computer itself as a Machine, run this and then the one command it prints:

```
docker exec customcode customcode enroll-command --name laptop
```

The try-out is thrown away at the end: [Remove it](docs/install.md#remove-it).

### Install it

**1. The server**, on an always-on Linux box with systemd:

```
curl -fsSL https://github.com/sspross/customcode-go/releases/latest/download/install.sh | sh
```

The script checks the download against its checksum, says what it needs `sudo` for,
starts the server as a service and offers to enroll the box as your first Machine.
A plain binary and the container image are the other two forms: [Install](docs/install.md).

**2. A Machine.** The server listens on its own host only, so first give it a URL the
Machine can reach: [Network](docs/network.md). Then choose "Enroll a Machine" in the
browser, or print the same one-time command on the server, and run it on the Machine:

```
sudo -u customcode /usr/local/bin/customcode enroll-command --data-dir /var/lib/customcode --name laptop
```

**3. The setup link.** The install script ends with a one-time link that creates the
account. This prints a new one:

```
sudo -u customcode /usr/local/bin/customcode setup-link --data-dir /var/lib/customcode
```

A pre-release is never `latest`. Name its version: the image is
`ghcr.io/sspross/customcode-go:<version>`, and the script comes from that release:

```
curl -fsSL https://github.com/sspross/customcode-go/releases/download/v<version>/install.sh | sh -s -- --version <version>
```

## Features

- **Rucksack:** one setup for every Machine: config per coding agent CLI, skills imported from GitHub, env variables per Project.
- **Terminals** that survive closed tabs, network drops and server restarts.
- **Drop:** drop a file onto a Terminal and it lands on that Machine.
- **Parcel:** an agent sends you a file and you download it in the browser.
- **Agent State:** each Terminal's tab, and each Project in the sidebar, shows working, blocked or idle.
- **Notebook:** todos and prompts per Project and global, which agents can read and write.
- **Telemetry:** model, context use and rate limits of a running agent (Claude Code, Antigravity).
- **Repo status:** branch, changes and the pull request of each Project.
- **Editor Tunnel:** open a Project in your desktop VS Code. Off until you enable it on a Machine.
- **OS updates:** a warning on a Machine with pending updates or a needed reboot.

The docs call a coding agent CLI a Harness and its config directory a Config Dir.
customcode installs no CLI and holds no login; each Machine brings its own.

<!-- harness-table:start -->
| Harness | Config Dir | Skills | Instructions file | Telemetry | Agent State | Minimum version |
| --- | --- | --- | --- | --- | --- | --- |
| Claude Code | `~/.customcode/claude`, set as `CLAUDE_CONFIG_DIR` | yes | `CLAUDE.md`; customcode's part: `@CUSTOMCODE.md` line in `CLAUDE.md` (deletable) | yes | yes | 2.1.295 |
| Pi | `~/.customcode/pi`, set as `PI_CODING_AGENT_DIR` | yes | `AGENTS.md`; customcode's part: appended to the system prompt (no off switch) | no | yes | 1.1.0 (1.6.1 for the trust prompt) |
| opencode | `~/.customcode/opencode`, set as `OPENCODE_CONFIG_DIR` | yes | `AGENTS.md`; customcode's part: `instructions` entry in `opencode.json` (deletable) | no | yes | 2.2.0 |
| Codex | `~/.customcode/codex`, set as `CODEX_HOME` | yes | `AGENTS.md`; customcode's part: one line in `AGENTS.md` asking the agent to read it (deletable) | no | yes | 0.170.0 (confirmed) |
| Antigravity | `~/.customcode/antigravity`, linked from `~/.gemini/config` | yes | `AGENTS.md`; customcode's part: always-on rule (no off switch) | yes | yes | 1.5.24 (confirmed) |
<!-- harness-table:end -->

## How it works

The server is one binary with one SQLite file, and no shell ever runs on it. Each
Machine runs an **Outpost**, a small program with your user's rights that dials out to
the server over one connection and owns that Machine's shells. Terminal bytes, the
**Rucksack**'s files and dropped files all ride that connection, so a Machine needs no
ssh keys and no open port. The browser is only a viewer.

```mermaid
flowchart LR
    browser["Browser<br/>any device, nothing installed"] -->|HTTPS| server["customcode server<br/>one binary, SQLite"]
    laptop["Machine: laptop<br/>Outpost, shells, agent CLIs"] -->|dials out| server
    vm["Machine: vm<br/>Outpost, shells, agent CLIs"] -->|dials out| server
```

## Not for you if

- you need teams, a second user or permissions: customcode is for one developer;
- you want to expose it to the public internet: it is built for a private network, with
  no passkeys, no 2FA and no rate limits;
- you want a hosted service: there is none;
- you need native Windows: the server runs on Linux (Docker covers macOS), Outposts on
  Linux and macOS, and WSL counts as Linux.

## Trust

- Nothing is sent to the project: no analytics, no crash reports, no update check.
- Every connection the server and the Outpost open is on a published list that the code
  enforces, and the browser loads nothing from a third party:
  [What leaves your machines](docs/what-leaves-your-machines.md).
- The logins of your coding agent CLIs stay on their Machine; the server never holds one.
- A release is checked by checksum, build attestation, SBOM and rebuild:
  [Verifying a release](SECURITY.md#verifying-a-release).
- Vulnerabilities go through GitHub private vulnerability reporting: [SECURITY.md](SECURITY.md).

## Docs

- [Install](docs/install.md), [Network](docs/network.md), [Machines](docs/machines.md),
  [Upgrading](docs/upgrading.md)
- [Harnesses](docs/harnesses.md), [Configuration](docs/configuration.md),
  [What leaves your machines](docs/what-leaves-your-machines.md)
- [Glossary](GLOSSARY.md), [Changelog](CHANGELOG.md), [Contributing](CONTRIBUTING.md),
  [Architecture notes](docs/architecture/README.md)

## Status and licence

customcode has one maintainer, who builds it for daily use. There is no roadmap promise.
Support is GitHub issues only, on best effort; an outside pull request may be closed
without review, so open an issue first. If maintenance stops, the repository is archived
with a notice. During `0.x` a release may break things, and the changelog names each break.

Apache-2.0: [LICENSE](LICENSE), [NOTICE](NOTICE).
