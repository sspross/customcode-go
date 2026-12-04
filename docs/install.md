# Install

## Try it in a container

One command, the same on macOS and Linux. It needs Docker and nothing else, and it
changes nothing outside Docker until you enroll a Machine.

```
docker run --name customcode --volume customcode-data:/var/lib/customcode --publish 127.0.0.1:8000:8000 ghcr.io/sspross/customcode-go:latest
```

The tag `latest` is the newest stable release. A pre-release has its exact tag only, so
to try one, write that tag in place of `latest`, here and under "Remove it":
`ghcr.io/sspross/customcode-go:<version>`.

What the command sets:

- `--publish 127.0.0.1:8000:8000`: the server is reachable from this computer only, at
  `http://localhost:8000`. Keep both port numbers equal: the server names its own port
  in the setup link and in the enroll command.
- `--volume customcode-data:/var/lib/customcode`: the database lives in the named volume
  `customcode-data`, so it outlasts the container.
- The server runs as a non-root user inside the container.

### Create the account

The first start prints a setup link in the log:

```
setup link: http://localhost:8000/accounts/setup/<token>
```

Open it and pick a username and a password. The link works once. Until it is used,
every start prints the same link; with an account, a start prints none.

The command runs in the foreground. Ctrl-C stops the server; `docker start customcode`
starts it again in the background and `docker logs customcode` shows its log.

### Enroll a Machine

The container cannot enroll the computer it runs on: a Machine is enrolled from the
Machine itself. In the browser, choose "Enroll a Machine" and run the command the dialog
shows in a terminal of this computer. The same command comes from the container:

```
docker exec customcode customcode enroll-command --name laptop
```

Because the URL is `http://localhost:8000`, the command works on a Machine that reaches
the server under `localhost`. There are two:

- this computer itself, enrolled the normal way, with the Outpost installed as a service
  of your user;
- a virtual machine that holds both the container and the Outpost.

Treat the try-out as one Machine. Every feature works on it.

### Remove it

The try-out is thrown away at the end; nothing converts it into a permanent install.

On the enrolled Machine:

```
~/.customcode/outpost/outpost uninstall
```

It prints what it removed and what stayed. Your Projects, the logins of your Harnesses
and files customcode did not write stay. On Linux, lingering stays enabled for your
user, as the enrollment set it.

Then the container, its data and the image:

```
docker rm --force customcode
docker volume rm customcode-data
docker image rm ghcr.io/sspross/customcode-go:latest
```
