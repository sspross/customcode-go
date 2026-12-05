# Env variables

- **The only thing carried per Project.** A Config Dir reaches every Project of a Machine; a variable
  reaches exactly the Projects it is ticked into, and none by default, because a secret should not be
  in a shell that does not need it.
- **A secret is write-only.** The API never returns its value; the spawn preview shows it masked
  (`PreviewOverlay`), and only a real spawn reads it (`SpawnOverlay`).
- **The names customcode sets at a spawn are refused** (`spawnenv.IsReserved`). A user variable could
  otherwise replace the terminal token or point a Harness at another Config Dir.
- **One function composes the environment of a spawn** (`spawnenv.Compose`), and the preview is built
  by its sibling from the same parts, so what the dialog shows is what the shell gets.
- **The server URL is sent as a placeholder** (`wire.ActiveEndpointSentinel`). The Outpost fills in the
  endpoint it is connected through; the server does not know which of several endpoints a Machine
  reached it by.
- **Values ride the `spawn` message and are not stored on the Machine.** A changed variable reaches a
  shell at its next spawn; a running shell keeps what it started with.
