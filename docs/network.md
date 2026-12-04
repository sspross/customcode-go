# Network

The server binds `127.0.0.1` by default: only programs on its own host reach it. Making
it reachable from your browser, your phone and your other Machines is a deliberate
step, and it always stays inside a private network. Exposing the server to the public
internet is not supported and not designed for.

Three ways are supported:

| Way | For | Certificate | Phone | Outposts on other Machines |
| --- | --- | --- | --- | --- |
| [localhost or an SSH forward](#localhost-or-an-ssh-forward) | the try-out, and the first minutes of an install | not needed | no | no, the server's own host only |
| [The host's Tailscale](#tailscale) | recommended for the always-on box | built in | yes | yes |
| [Your own domain plus a certificate](#your-own-domain-plus-a-certificate) | any other private network: WireGuard, a LAN, NetBird, ZeroTier | from your ACME client | yes | yes |

The second and the third way both end in https with a publicly trusted certificate.
That is what a browser asks for before it allows clipboard access.

## The URL

The URL is the one address your browser and your Outposts reach the server at, for
example `https://customcode.example.com`. The server uses it for three things:

- the Origin check: a browser request that changes something, and every browser
  WebSocket, must come from a page loaded from the URL;
- the enroll command, which names the URL as the place the Outpost downloads from and
  dials;
- the endpoint list it hands every Outpost on each connect.

Rules:

- Unset, the URL is `http://localhost:<port>`.
- `localhost` and `127.0.0.1` are always accepted by the Origin check, on any port, on
  top of the URL. An SSH forward therefore keeps working after the URL is set.
- The setting is `--url` or `CUSTOMCODE_URL`. The Tailscale command below stores the
  URL in the database instead. A URL given by flag or environment wins over the stored
  one.
- The server reads the URL at start. A change needs a restart.

[configuration.md](configuration.md) lists every setting and where each one is given.
Under the install script, settings go into a systemd drop-in:
[install.md](install.md#settings-on-an-installed-server).

## localhost or an SSH forward

Nothing to set up. On the server's own host, open `http://localhost:8000`. From another
computer, forward the port over SSH and open the same address there:

```
ssh -L 8000:localhost:8000 <user>@server
```

`server` stands for the name you reach the host by over SSH. The install script prints
this line with your user and host filled in while the URL is unset.

- The clipboard works, because a browser treats `localhost` as a secure context.
- A phone cannot use it.
- Only the server's own host can be a Machine: an Outpost anywhere else has no
  `localhost` that leads to the server. The enroll dialog says so beside the command
  while the URL is localhost. It does not block the command.

This is the way of the try-out. For an always-on box it is the state right after the
install, until you pick one of the next two.

## Tailscale

Recommended for the always-on box. `tailscale serve` on the server's host terminates
https with a certificate for the host's name in your tailnet and forwards to the
server on loopback. The server keeps listening on `127.0.0.1` only.

What you need first: Tailscale installed and logged in on the server's host, and HTTPS
certificates enabled for your tailnet in the Tailscale admin console. Every device you
browse from and every Machine must be in the same tailnet.

One customcode command sets it up. Under the install script, run it after the server
has started once:

```
sudo /usr/local/bin/customcode tailscale --data-dir /var/lib/customcode --port 8000
sudo systemctl restart customcode.service
```

The command reads the node's name from `tailscale status --json`, then shows what it
will do and asks:

```
This runs:
  tailscale serve --bg http://127.0.0.1:8000
and sets the URL to https://<node name>
Continue? [y/N]
```

On `y` it runs that line and stores `https://<node name>` as the URL. On anything else
it changes nothing. `--yes` skips the question; the line is still shown first. If the
`tailscale serve` line fails, the URL is left as it was. What that line prints is shown
while it runs. When it has not finished after two minutes, for instance because it
printed a link and waits for you to open it, the command stops it, leaves the URL as it
was and asks you to run the command again. The restart makes the running
server use the new URL.

Notes:

- `--port` is the port the server listens on. It is `8000` unless you changed it.
- The command is run as root because it needs two rights at once: running
  `tailscale serve`, and writing to the data directory of the `customcode` user. Do not
  run it as root before the server has started once: the database must exist first, so
  its files keep their owner.
- The install script offers this same command when it finds `tailscale` on the host,
  shows it first, and restarts the server after it.
- With the plain binary, run `customcode tailscale --data-dir <dir>` as a user who may
  run `tailscale serve` and may write the data directory, then restart the server.
- The container image holds no `tailscale` program. Run
  `tailscale serve --bg http://127.0.0.1:8000` on the host yourself and start the
  container with `--env CUSTOMCODE_URL=https://<node name>`.

To turn it off, switch the proxy off the way `tailscale serve` printed when it started
(for a default setup, `sudo tailscale serve --https=443 off`), and change the URL as
under [Changing the URL](#changing-the-url). The command stored the URL in the
database; a `CUSTOMCODE_URL` in the service's environment overrides it.

The setup was built and tested against a stand-in for the `tailscale` program. It has
not been run against a real tailnet yet.

## Your own domain plus a certificate

For any other private network. You need:

- a DNS name you own, for example `customcode.example.com`, that resolves to the
  server's private address for your devices and your Machines;
- a certificate for that name from a public authority. With the DNS-01 challenge an
  ACME client (lego, acme.sh, Caddy and others) gets one without the server being
  reachable from the internet.

There are two ways to serve it.

### The server reads the certificate files

Give the server the certificate file and the key file, a wider bind and the URL. Under
the install script these go into the drop-in
([install.md](install.md#settings-on-an-installed-server)):

```
[Service]
Environment=CUSTOMCODE_LISTEN=0.0.0.0
Environment=CUSTOMCODE_URL=https://customcode.example.com:8000
Environment=CUSTOMCODE_TLS_CERT=/etc/customcode/tls/fullchain.pem
Environment=CUSTOMCODE_TLS_KEY=/etc/customcode/tls/privkey.pem
```

With the plain binary the same settings are flags:

```
./customcode-linux-amd64 serve --data-dir ./customcode-data --listen 0.0.0.0 --url https://customcode.example.com:8000 --tls-cert ./fullchain.pem --tls-key ./privkey.pem
```

- **Listen address.** `0.0.0.0` binds every interface of the host. Name the address of
  the private interface instead to bind only that one. Anything other than loopback
  opens the server to the networks that interface is on.
- **Port.** The server runs as an unprivileged user and cannot bind port 443. Keep a
  port above 1023 and write it into the URL, as above.
- **Files.** The certificate file is PEM and holds the full chain. The key file is PEM
  and belongs to it. Give both or neither; one alone is refused at start. Both must be
  readable by the user the server runs as (`customcode` under the install script). The
  directories of an ACME client are often readable by root only, so let its renewal
  hook copy the pair to a place that user can read. The paths above are examples.
- **Reload.** The server looks at both files on every new connection and loads a
  changed pair by itself. No restart and no signal. A pair that does not load, such as
  a new certificate beside the old key in the middle of a renewal, is not used: the
  server keeps the last good pair and logs one error line.
- The server speaks TLS 1.2 or newer.

### A terminator in front

The server speaks plain http on loopback and a reverse proxy on the same host holds
the certificate. Set only the URL (`CUSTOMCODE_URL=https://customcode.example.com`) and
leave the listen address alone. The proxy must:

- forward WebSocket upgrades;
- pass the `Origin` header through unchanged;
- send `X-Forwarded-Proto: https`, which the server reads to mark its cookies as
  secure.

This is also how the container form is carried to a private network: the published
port stays on `127.0.0.1` and the proxy runs on the host.

## Plain http on a private address

Allowed, not recommended. Setting a wider listen address and an `http://` URL with no
certificate works and the server starts. What you get:

- The UI shows a permanent notice that copy is unavailable: browsers allow clipboard
  access only over https or on localhost.
- Your password, the session cookie, every enroll token, every Outpost credential and
  all Terminal traffic cross the network unencrypted by customcode. Only the private
  network itself protects them.

## Changing the URL

The server hands its current endpoint list to an Outpost each time that Outpost
connects, and the Outpost saves it and dials it from then on. Nothing is pushed to an
Outpost that is not connecting. A change of the URL therefore goes like this:

1. Set the new URL and restart the server.
2. Each Outpost reconnects on the address it knows, the old one. It receives the new
   list and uses it from its next connect.
3. A Machine whose Outpost could not reach the server on the old address after the
   change never learns the new one. Its row reads "re-enroll".

So keep the old address working until every Machine has reconnected once. The first
change, away from `http://localhost:8000`, needs no care: only the server's own host
can have been enrolled on it, and loopback keeps working there.

Right after the restart every Machine row reads "re-enroll" for a moment, until its
Outpost is back. An Outpost retries with a growing pause of at most 30 seconds. A row
that still says it after a minute or two means it.

To re-enroll a Machine, open it in the UI, press "Re-enroll" and run the shown command
on that Machine. From the server's shell, `enroll-command --name <name>` prints the
same command for a Machine that exists already. The Machine keeps its row and its
Projects. The command installs the Outpost service again, which ends the Terminals
that still run on that Machine.

## A separate address for the Outposts

Advanced, and outside the install path. `--outpost-url` or `CUSTOMCODE_OUTPOST_URL`
gives the Outposts another address than the browser's. Outposts are then handed that
address in the endpoint list; the browser and the enroll command keep the URL. Unset,
the Outposts use the URL.

## Not supported

- **A private certificate authority.** Its root would have to be installed on every
  browser, every phone and every Machine.
- **Self-signed certificates.** Safari on iOS refuses the WebSocket.
- **Tailscale embedded in the server** (`tsnet`). The host's own Tailscale is used.
- **Built-in ACME.** The server requests no certificate. It reads the two files your
  ACME client writes.
- **Headscale-specific instructions.** Use the own-domain way, as for any other
  private network.
- **The public internet.**
