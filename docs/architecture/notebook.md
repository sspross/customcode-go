# Notebook

- **Two callers, one set of routes** (`forCaller`). A request with a terminal token that resolves is an
  agent in that Terminal and is scoped to the Terminal's Project or the global Notebook; anything else
  must hold a session. An agent therefore needs no session and no CSRF token, and cannot name another
  Project.
- **Every write is one immediate transaction.** That is what keeps the order of todos consistent when a
  browser and an agent write at once; there is no lock per scope to forget.
- **The socket says that something changed, never what** (`SocketPath`). A frame carries the Project id
  of a committed write and every browser refetches. The rows have one source, the REST answer, and a
  missed frame costs a stale list until the next one, not a wrong one.
- **A socket without a session is accepted and then closed** with `UnauthenticatedCloseCode`, unlike
  the Terminal socket's HTTP status. The SPA's reconnecting socket would retry a refused handshake for
  ever; a close code tells it to stop and send the user to the login.
- **The broadcaster lives per server**, created in the route set (`newChanges`), so two test servers
  never hear each other.
- **Two item types, `todo` and `prompt`.** The type is a `CHECK` in the table, not only a rule in Go, so
  a row of a type the SPA cannot draw cannot exist.
