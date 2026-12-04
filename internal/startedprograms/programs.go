package startedprograms

import (
	"slices"
	"strings"

	"github.com/sspross/customcode-go/internal/docblock"
	"github.com/sspross/customcode-go/internal/harness"
)

const (
	blockName   = "started-programs"
	githubCLI   = "gh"
	versionFlag = "--version"
)

type Program struct {
	Feature     string
	Runs        string
	When        string
	Connections string
	CallSites   []string
}

var ServerCallSites = []string{"internal/servercli/tailscale.go"}

var ByTheOutpost = []Program{
	{
		Feature:     "Terminals",
		Runs:        "your login shell (`$SHELL -l`, or `/bin/sh -l` when `SHELL` is not set)",
		When:        "each time a Terminal is started",
		Connections: "whatever you, and the programs you start in the Terminal, connect to",
		CallSites:   []string{"internal/outpostpty/terminal.go"},
	},
	{
		Feature:     "Harness discovery",
		Runs:        "your login shell once more, as `$SHELL -l -i -c`, to print its `PATH`",
		When:        "once per start of the Outpost, before the first program below is looked up",
		Connections: "none by the command itself; your shell reads its startup files, as it does in a Terminal",
		CallSites:   []string{"internal/harnessprobe/login_path.go"},
	},
	{
		Feature:     "Harness discovery",
		Runs:        versionProbes(),
		When:        "each time the Outpost connects to your server and after each Config Dir apply, for each of these programs found on that `PATH`",
		Connections: "the program's own, if it makes any for a version query",
		CallSites:   []string{"internal/harnessprobe/probe.go"},
	},
	{
		Feature:     "Repo status",
		Runs:        "`git`, with commands that only read: `rev-parse`, `symbolic-ref`, `remote get-url`, `diff`, `status`, `rev-list`",
		When:        "while your browser shows a Project of that Machine, about every 10 seconds, and when you press refresh",
		Connections: "none: no command contacts a remote",
		CallSites:   []string{"internal/repostatus/collector.go"},
	},
	{
		Feature:     "Repo status, the pull-request part",
		Runs:        "`gh`: `gh auth status`, `gh pr view` and `gh api search/issues`",
		When:        "while your browser shows a Project whose `origin` remote is on `github.com`, about once a minute, and when you press refresh",
		Connections: "GitHub, with your own `gh` login",
		CallSites:   []string{"internal/repostatus/collector.go"},
	},
	{
		Feature:     "OS updates",
		Runs:        "`apt-get -s upgrade`, a simulated upgrade that installs nothing",
		When:        "after each connect to your server and then every 5 minutes, on a Machine that has `apt-get`",
		Connections: "none: the simulation reads the package lists already on the Machine",
		CallSites:   []string{"internal/osupdates/probe.go"},
	},
	{
		Feature:     "Editor Tunnel",
		Runs:        "Microsoft's `code` CLI: `code tunnel user login`, `service install`, `service uninstall`, `unregister`, `user logout` and `status`",
		When:        "the login and the service commands only when you enable, restart or disable the tunnel, or remove the Outpost after you enabled it; `code tunnel status` once a minute while the Outpost is connected, on every Machine that has a `code` CLI on that `PATH` or downloaded by customcode",
		Connections: "GitHub for the device login and Microsoft's tunnel relay",
		CallSites:   []string{"internal/outposttunnel/step.go"},
	},
	{
		Feature:     "Outpost as a service",
		Runs:        "`systemctl --user` and `loginctl` on Linux, `launchctl` on macOS",
		When:        "when you run `outpost install` or `outpost uninstall`, and when you remove a Machine together with its Outpost",
		Connections: "none",
		CallSites:   []string{"internal/outpostservice/install.go"},
	},
	{
		Feature:     "Outpost upgrade",
		Runs:        "the downloaded Outpost build with `self-test`, which starts `/bin/sh` once to echo one line; then the running Outpost replaces itself with that build",
		When:        "when your server offers another Outpost build",
		Connections: "none by these programs; the Outpost downloads the build from your own server",
		CallSites:   []string{"internal/outpostupgrade/selftest.go", "internal/outpostupgrade/upgrader.go"},
	},
	{
		Feature:     "Telemetry",
		Runs:        "the Outpost binary itself, as a detached process: one to send a report, one to refresh the model-scoped weekly limit",
		When:        "when a Harness runs the status line command inside a customcode Terminal",
		Connections: "the Outpost rows of the table above: your own server, and `api.anthropic.com` for the weekly limit",
		CallSites:   []string{"internal/outpostcli/statusline_sender.go", "internal/outpostcli/statusline_usage.go"},
	},
}

func versionProbes() string {
	var probes []string
	for _, each := range harness.All() {
		probes = append(probes, "`"+strings.Join(each.ProbeArgv(), " ")+"`")
	}
	probes = append(probes, "`"+githubCLI+" "+versionFlag+"`")
	return "each Harness CLI and `gh` with its version flag: " + strings.Join(probes, ", ")
}

func OutpostCallSites() []string {
	var files []string
	for _, program := range ByTheOutpost {
		for _, file := range program.CallSites {
			if !slices.Contains(files, file) {
				files = append(files, file)
			}
		}
	}
	slices.Sort(files)
	return files
}

func Table(programs []Program) string {
	var table strings.Builder
	table.WriteString("| Feature | The Outpost runs | When | Connections of that program |\n| --- | --- | --- | --- |\n")
	for _, program := range programs {
		table.WriteString("| " + strings.Join([]string{program.Feature, program.Runs, program.When, program.Connections}, " | ") + " |\n")
	}
	return table.String()
}

func ReplaceDocBlock(page string) (string, error) {
	return docblock.Replace(page, blockName, Table(ByTheOutpost))
}
