package outpostservice

import (
	"html"
	"path/filepath"
	"strings"

	"github.com/sspross/customcode-go/internal/outpostpath"
)

const (
	SystemdUnitName   = "customcode-outpost.service"
	LaunchAgentLabel  = "com.customcode.outpost"
	RunSubcommand     = "run"
	ForegroundCommand = outpostpath.BinaryTilde + " " + RunSubcommand

	logFileName             = "outpost.log"
	lingeringRecordFileName = "lingering-switched-on"
	restartDelaySeconds     = "5"
	systemdHomeSpecifier    = "%h"
	systemdUnitDirectory    = ".config/systemd/user"
	launchAgentsDirectory   = "Library/LaunchAgents"
	launchAgentFileSuffix   = ".plist"
	serviceFileMode         = 0o644
	serviceDirectoryMode    = 0o755
	privateDirectoryMode    = 0o700
	launchAgentPlistDoctype = `<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">`
)

func SystemdUnitPath(homeDirectory string) string {
	return filepath.Join(homeDirectory, filepath.FromSlash(systemdUnitDirectory), SystemdUnitName)
}

func LaunchAgentPath(homeDirectory string) string {
	return filepath.Join(homeDirectory, filepath.FromSlash(launchAgentsDirectory), LaunchAgentLabel+launchAgentFileSuffix)
}

func LogPath(homeDirectory string) string {
	return filepath.Join(outpostpath.Directory(homeDirectory), logFileName)
}

func LingeringRecordPath(homeDirectory string) string {
	return filepath.Join(outpostpath.Directory(homeDirectory), lingeringRecordFileName)
}

func SystemdUnit() string {
	binary := systemdHomeSpecifier + strings.TrimPrefix(outpostpath.BinaryTilde, "~")
	return strings.Join([]string{
		"[Unit]",
		"Description=customcode Outpost",
		"StartLimitIntervalSec=0",
		"",
		"[Service]",
		"ExecStart=" + binary + " " + RunSubcommand,
		"Restart=on-failure",
		"RestartSec=" + restartDelaySeconds,
		"",
		"[Install]",
		"WantedBy=default.target",
		"",
	}, "\n")
}

func LaunchAgent(homeDirectory string) string {
	binary := html.EscapeString(outpostpath.Binary(homeDirectory))
	log := html.EscapeString(LogPath(homeDirectory))
	return strings.Join([]string{
		`<?xml version="1.0" encoding="UTF-8"?>`,
		launchAgentPlistDoctype,
		`<plist version="1.0">`,
		"<dict>",
		"\t<key>Label</key>",
		"\t<string>" + LaunchAgentLabel + "</string>",
		"\t<key>ProgramArguments</key>",
		"\t<array>",
		"\t\t<string>" + binary + "</string>",
		"\t\t<string>" + RunSubcommand + "</string>",
		"\t</array>",
		"\t<key>RunAtLoad</key>",
		"\t<true/>",
		"\t<key>KeepAlive</key>",
		"\t<dict>",
		"\t\t<key>SuccessfulExit</key>",
		"\t\t<false/>",
		"\t</dict>",
		"\t<key>StandardOutPath</key>",
		"\t<string>" + log + "</string>",
		"\t<key>StandardErrorPath</key>",
		"\t<string>" + log + "</string>",
		"</dict>",
		"</plist>",
		"",
	}, "\n")
}
