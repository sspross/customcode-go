# Agent State

- **The only source is the Harness's own report** through OSC 7501 (ADR 0005 in `docs/adr`). The
  Outpost reads it from the Terminal's bytes (`internal/osc7501`) and reduces it to what is shown
  (`agentstate.Shown`). No hooks, no screen parsing and no timers, because each of those guesses.
- **The Outpost returns a state to none itself.** No Harness reports when it is killed. The Outpost
  follows the reporting process (ADR 0006) and sends none when it ends, when the shell ends and when a
  shell is replaced, before the `exit` or the `spawn_result`, so the server never clears on a guess.
- **None is an absent key.** After a connect the Outpost reports only states that are not none; a
  Terminal the server hears nothing about shows nothing.
- **The server holds states per connection, in memory** (`internal/agentstatus`). A disconnect or a
  superseding connection drops them and the Outpost's report after the next connect restores them, so
  a state can never outlive the Machine that reported it.
- **A state shows only for a Terminal whose Project is on the reporting Machine.** A Project can move to
  another Machine while a shell of the old one runs; the old Machine's report must not light the row.
- **The roll-up per Project is done on the server**, in the status poll (`project_agent_states`):
  blocked wins over working, working over idle. The browser renders a verdict and derives none.
