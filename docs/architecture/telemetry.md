# Telemetry

- **The reporter is a subcommand of the Outpost** (`outpostpath.ReporterCommand`), not a script in the
  Config Dir. It needs no interpreter on the Machine and is upgraded with the Outpost.
- **The send is detached.** A Harness runs its status line command often and waits for the line. The
  command starts a copy of itself in a new session (`startDetachedSender`), hands it the report on a
  pipe and prints the line at once. A slow or unreachable server never delays the line, and the copy
  outlives the command that started it.
- **A report is at most `statusline.MaxReportBytes`.** That is the smallest pipe buffer, so the write to
  the copy cannot block the line either. A larger report is not sent.
- **The answer is ignored and nothing is retried.** The next line carries a fresh report.
- **The copy posts through the outbound gate**, built for the one URL the Terminal was given, and
  follows no redirect: a reporter can reach its own server and nothing else.
- **Outside a customcode Terminal nothing is sent.** Both the server URL and the terminal token must be
  in the environment (`statusline.DestinationOf`); the mark on the line shows that a report went out.
- **The URL in the environment is not trusted by itself.** Anything in a Terminal can set the variable,
  and the report carries the terminal token. The reporter sends only to a URL that is one of the
  endpoints in the Outpost's own config on that Machine (`enrolledEndpointsOn`); any other URL counts
  as "outside a Terminal".
- **The server keeps a snapshot per Terminal in memory only.** It is dropped when the Terminal's token
  is reset (`OnReset`), so a respawned shell never shows the model of the one before.
- **The model-scoped weekly limit is fetched the same way, by a second detached copy**
  (`startDetachedClaudeUsageRefresh`), because the status line input lacks it. The copy reads the
  Machine's Claude Code login itself, so the token is never an argument of a process. The attempt is
  marked before the copy starts (`ClaimRefresh`): a fetch that fails is not repeated on every line.
