---
status: accepted
---

# Read Agent State from the Harness's own OSC 7501 reports

A Terminal should show whether its agent is working, blocked on the user or idle. The Python version tried Harness hook events for this and dropped them as unreliable. We decided that Agent State has exactly one source: what the Harness reports about itself through the Program Status Protocol (OSC 7501), read by the Outpost from the PTY byte stream. All five Harnesses report this way, Antigravity included. A Harness that does not report shows no state rather than a guessed one.

The decision rests on a live capture of the raw PTY bytes of each Harness: Claude Code 2.1.336, Codex 0.170.0, opencode 2.4.4, Pi 1.8.0 and Antigravity 1.5.24, on one Machine (Linux, aarch64).

## Considered Options

- **Harness hook events.** Rejected: unreliable in the Python version and, independently, in a comparable tool that added hook-reported state and removed it again after stuck `working`, uncleared `blocked` and missed questions. The Harness docs explain why: Claude Code's `Stop` hook does not run after a user interrupt, its permission hook fires seconds late, no event fires when a dialog is answered, and Codex skips a hook until the user trusts it.
- **Parsing the screen.** Rejected: rules per Harness break with each change of its UI, which makes them a standing maintenance task.
- **Timers and output silence.** Rejected: a long tool call is silent while the agent works.
- **Driving each Harness through its SDK or RPC mode.** Rejected: customcode runs the Harness's own TUI in a PTY.
- **Antigravity through its status line reporter.** This was the first reading, taken before the capture showed that Antigravity speaks OSC 7501 too. Rejected: the status line shows a question prompt as `tool_use` and the trust prompt as `initializing`, so it misses both. The reporter stays for Telemetry only.
- **The browser answers the `OSC 7501 ; ?` support query.** Rejected: state must work with no viewer attached. The Outpost answers, the browser never does.
- **Setting an environment variable so Pi reports without the query.** Rejected: the reply is enough and stays the single path.
- **Showing `done`, `error` and the blocked kind as states of their own.** Rejected: three states are shown. `done` and `error` show as idle, and the kind (permission, question, auth) is not shown.
- **Treating no report as idle.** Rejected: none is its own case and shows nothing. It covers a plain shell, a Harness below its minimum version and a Harness that has not reported yet.
- **Notifications (browser, sound, push) and a count in the tab title.** Not in the first version. A known follow-up, not ruled out for good.

## Consequences

- The Outpost answers every `OSC 7501 ; ?` query with `ESC ] 7501 ; ? ESC \`, with or without a viewer attached. Claude Code, Pi and Antigravity stay silent for the whole session without the reply, and Pi asks a second time after its trust prompt.
- The parser accepts the query and the reports with either terminator (`BEL` or `ESC \`), accepts fields in any order and ignores unknown fields. A record with `id=` is a child record; only the root record carries the Terminal's state. `clear` means none.
- No Harness sends anything on `SIGKILL`, and Antigravity sends no `clear` on a clean exit. The Outpost therefore clears the state itself when the reporting process ends, when the Terminal's shell ends and when the Machine disconnects.
- Agent State is live only and never stored. It appears on each Terminal's tab and, rolled up, on the Project's Presence dot, where blocked wins over working and working over idle.
- The per-Harness table states minimum versions: Claude Code 2.1.295, opencode 2.2.0 (the 1.x line has no reports), Pi 1.1.0 (1.6.1 for the trust prompt). Codex 0.170.0 and Antigravity 1.5.24 are confirmed; their first reporting release is not determined. Codex's source carries the reports from 0.163.0 on (states only; the blocked kind and `done` follow in 0.164.0), but no release before 0.170.0 was run, so the table states 0.170.0.
- Known limits: Codex's "Task is still running" dialog does not report blocked. macOS was not captured. Pi's full turn and its interrupt were missing from the capture and were checked later with all five Harnesses in a browser against a real Outpost: a Pi turn ends with `done` and nothing follows on the next keystroke, and Escape during a turn reports `idle` at once. That check ran against a local stand-in model, because the provider rejected the only key on the Machine at the time, and was repeated against a real model of a hosted provider with the same result: `working`, then `done`, nothing on the next keystroke, `idle` within 50 ms of Escape, `app=pi`. A turn that ran a shell command reported no `blocked`; a Pi dialog during a turn was not seen.
- Presence keeps its meaning and gains the rolled-up Agent State. "Agent status", "busy flag" and "activity indicator" stay avoided terms and point at Agent State.
