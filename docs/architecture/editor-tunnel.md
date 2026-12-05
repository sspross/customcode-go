# Editor Tunnel

- **Off by default and enabled per Machine**, because enabling downloads Microsoft's `code` CLI and
  opens a connection to Microsoft's relay. Both are named before the user confirms and listed in
  `docs/what-leaves-your-machines.md`.
- **The desired state is the Machine's row; the Outpost reports the actual one.** An `editor_tunnel`
  frame can be lost with the socket, so the server compares the first `editor_tunnel_status` of every
  connection with the row and sends `enable` or `disable` again when they disagree.
- **A change the user asks for settles the question for that connection** (`settledOver`). Without it
  the reconcile could overrule a change made between the connect and the first report (`hub.md`).
- **The Outpost starts `code` only where the tunnel was enabled** (`EnabledBefore`). The state an
  enable leaves on the Machine, its data directory and a downloaded CLI, is the Outpost's memory of it
  across a restart. A Machine with the user's own `code` CLI and no enabled tunnel reports off
  without starting anything; uninstall uses the same test and never touches a tunnel customcode did
  not make.
- **Only the latest frame counts.** A later frame abandons the step in flight, and only its own outcome
  is reported: the user pressed disable while the login waited.
- **Steps of one home directory run one at a time** (`workOf`), across the service and an
  `outpost uninstall` started beside it.
- **A step in flight ends with the Outpost** (`Close`). The login waits up to fifteen minutes for the
  user; a stopped Outpost must not leave it behind.
- **The tunnel name is computed on the server** (`editortunnel.Name`) and stored, so a restart reuses
  the name the user already sees in the editor.
- **Removing a Machine sends `disable` before `uninstall`**, in the removal's transaction, while the
  connection still authenticates.
