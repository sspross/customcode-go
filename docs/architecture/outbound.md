# Outbound gate

The promise to the user is a complete list of the hosts customcode contacts
(`docs/what-leaves-your-machines.md`). A list written by hand goes stale with the first forgotten call,
so the list is the code.

- **`outbound.Connections` is the only list.** The docs block is generated from it and a test fails when
  they differ.
- **The gate refuses at dial time** (`outbound.ErrHostNotListed`), before a socket opens. It checks the
  address actually dialed, so a redirect to an unlisted host fails like a direct call.
- **A gate reaches only the rows of its own program.** The server cannot reach an Outpost's hosts and
  the other way round. An Outpost's own server is matched by host and port; listed hosts are port 443.
- **No proxy from the environment.** A proxy would be a host that is not on the list.
- **Nothing else may open a connection.** `direct_clients_test.go` fails a Go file outside the package
  that builds an HTTP client, a transport or a dialer, or uses the default ones. The WebSocket library
  falls back to the default client when none is passed, which that check cannot see; a dial therefore
  always passes the gate's client.
- **The install script is on the list too** (`outbound.InstallScript`), and a test fails an address in
  the script that the list lacks.
- **The browser is held to the same promise** by a scan of the built bundle and the server-rendered
  pages (`repocheck.ThirdPartyRequestFindings`).
