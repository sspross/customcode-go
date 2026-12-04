---
status: accepted
---

# Bind loopback and support three ways to reach the server privately

A stranger must be able to reach their own server from a browser, a phone and the Outposts on other Machines without exposing it to the public internet, and without being forced onto one network product. We decided that the server binds `127.0.0.1` by default and that exactly three ways of reaching it are supported and documented: localhost or an SSH forward for the try-out, the host's own Tailscale through `tailscale serve` as the recommended way for an always-on box, and the user's own domain with a DNS-01 certificate for any other private network (WireGuard, a LAN, NetBird, ZeroTier). The server speaks plain http behind a terminator, or https from a certificate file and a key file it is given and reloads on change. One explicit URL setting serves the Origin check and the enroll command, for the browser and the Outposts alike; unset means `http://localhost:<port>`, and `localhost` and `127.0.0.1` are always accepted on top of it.

Only the clipboard needs a secure context in the browser, and a secure context is https with a publicly trusted certificate, `http://localhost` or `http://127.0.0.1`. That is why the two ways that reach beyond one machine both end in a publicly trusted certificate.

## Considered Options

- **Public internet exposure.** Out of scope. The threat model assumes a private network and one user.
- **Tailscale as a requirement.** Rejected: it must stay optional. It is the recommended way because `tailscale serve` brings the certificate with it, not the only one.
- **Embedded Tailscale (`tsnet`).** Rejected: a very large dependency tree and a second node identity, both working against an install a stranger can verify.
- **Built-in ACME with DNS-01.** Rejected: it needs one plugin per DNS provider and a DNS API credential inside customcode. Any ACME client (lego, acme.sh, Caddy) can write the two files the server reads.
- **A private CA.** Rejected: its root must be installed on every browser, every phone and every Machine, and the Outpost would need a CA setting.
- **Self-signed certificates.** Rejected: Safari on iOS refuses the WebSocket.
- **Headscale-specific documentation.** Rejected: its stable release issues no certificate, so it is covered by the own-domain way like any other private network.
- **Refusing to start on plain http outside localhost.** Rejected: the transport may already be encrypted by the private network. It is allowed and not recommended; the UI shows a permanent notice that copy is unavailable and why.
- **A pairing or relay mechanism for the phone.** Rejected: the phone reaches the server the same way a browser does, through the second or third way.

## Consequences

- An install leaves the server on loopback and never exposes it without being asked. Its output names the next steps: the SSH forward line and the Tailscale command. When Tailscale is found on the host, the install offers to run that command.
- One customcode command runs `tailscale serve` and sets the URL. It shows what it will run first.
- Enrolling while the URL is localhost is not blocked. The enroll dialog says that the command works on this machine only.
- The server sends its current endpoint list to every Outpost on each connect, and the Outpost saves it, so a changed URL reaches every connected Machine. A Machine that was offline during the change must be re-enrolled, and its row says so.
- A separate Outpost endpoint is an advanced setting, documented but outside the install path.
- Product texts (startup checks, errors, UI hints) name no network product. This record and `docs/network.md` are the places that name one.
