# Harnesses

A Harness is a coding CLI that customcode carries a Config Dir for. customcode never
installs a Harness and never holds its login: you install the CLI on each Machine and
sign in there.

## What each Harness supports

The table is generated from `internal/harness`. Do not edit it by hand; run `make docs`.

<!-- harness-table:start -->
| Harness | Config Dir | Skills | Instructions file | Telemetry | Agent State | Minimum version |
| --- | --- | --- | --- | --- | --- | --- |
| Claude Code | `~/.customcode/claude`, set as `CLAUDE_CONFIG_DIR` | yes | `CLAUDE.md`; customcode's part: `@CUSTOMCODE.md` line in `CLAUDE.md` (deletable) | yes | yes | 2.1.295 |
| Pi | `~/.customcode/pi`, set as `PI_CODING_AGENT_DIR` | yes | `AGENTS.md`; customcode's part: appended to the system prompt (no off switch) | no | yes | 1.1.0 (1.6.1 for the trust prompt) |
| opencode | `~/.customcode/opencode`, set as `OPENCODE_CONFIG_DIR` | yes | `AGENTS.md`; customcode's part: `instructions` entry in `opencode.json` (deletable) | no | yes | 2.2.0 |
| Codex | `~/.customcode/codex`, set as `CODEX_HOME` | yes | `AGENTS.md`; customcode's part: one line in `AGENTS.md` asking the agent to read it (deletable) | no | yes | 0.170.0 (confirmed) |
| Antigravity | `~/.customcode/antigravity`, linked from `~/.gemini/config` | yes | `AGENTS.md`; customcode's part: always-on rule (no off switch) | yes | yes | 1.5.24 (confirmed) |
<!-- harness-table:end -->

- **Config Dir:** where the Outpost applies the Harness's part of the Rucksack on a
  Machine, and how the Harness finds it. A Terminal gets the named variable set. A
  Harness that reads a fixed directory gets a link there instead.
- **Skills:** the skills in the Rucksack reach this Harness.
- **Instructions file:** the file that is yours to write, and how customcode's own
  instructions reach the agent beside it.
- **Telemetry:** the Harness reports model, context use and rate limits to your server.
- **Agent State:** the Harness reports working, blocked and idle for its Terminal.
- **Minimum version:** the oldest release that reports Agent State.

## Minimum versions

- A Harness below its minimum version still runs in a Terminal. It shows no Agent State.
- A second version named for the trust prompt is the first release whose reports
  also arrive when the Harness shows its trust prompt.
- "Confirmed" means the reports were checked on that release. Older releases may
  report too; the first one that does is not determined.

## Signing in

Sign in inside a customcode Terminal on the Machine, so the login lands in the
Config Dir that customcode's Terminals use. A login stays on its Machine. customcode
reads one of them, Claude Code's, to ask Anthropic for the model-scoped weekly limit;
`what-leaves-your-machines.md` says what that request carries.

- **Codex:** if this Machine has no browser, run `codex login --device-auth`. It
  prints a code you enter on any device. Plain `codex login` returns through the
  Machine's own localhost, which a browser on another device cannot reach. The
  device flow may need enabling in your ChatGPT account or workspace settings.
- **Antigravity:** run `agy` once and sign in. If this Machine has no browser, `agy`
  prints a URL: open it on any device, sign in, and paste the code it shows back
  into the Terminal.
