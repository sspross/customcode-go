package outbound

type Program string

const (
	Server        Program = "server"
	Outpost       Program = "Outpost"
	InstallScript Program = "install script"
)

type Connection struct {
	Feature   string
	Program   Program
	Hosts     []string
	OwnServer bool
	When      string
}

var Connections = []Connection{
	{
		Feature: "Skill import",
		Program: Server,
		Hosts:   []string{"codeload.github.com"},
		When:    "when you import or update a skill source",
	},
	{
		Feature: "Model-scoped weekly limit",
		Program: Outpost,
		Hosts:   []string{"api.anthropic.com"},
		When:    "while Claude Code runs on a Machine that holds a Claude Code login",
	},
	{
		Feature: "Editor Tunnel",
		Program: Outpost,
		Hosts:   []string{"update.code.visualstudio.com", "vscode.download.prss.microsoft.com"},
		When:    "when you enable the Editor Tunnel on a Machine that has no `code` CLI: one download of Microsoft's `code` CLI",
	},
	{
		Feature: "Install and upgrade",
		Program: InstallScript,
		Hosts:   []string{"github.com", "release-assets.githubusercontent.com"},
		When:    "when you run the install command",
	},
	{
		Feature:   "Outpost to your own server",
		Program:   Outpost,
		OwnServer: true,
		When:      "always, while the Outpost runs",
	},
}
