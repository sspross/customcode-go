package outpostcli

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/sspross/customcode-go/internal/cli"
	"github.com/sspross/customcode-go/internal/outpostpath"
	"github.com/sspross/customcode-go/internal/outpostservice"
	"github.com/sspross/customcode-go/internal/outposttunnel"
	"github.com/sspross/customcode-go/internal/outpostuninstall"
)

const (
	uninstallCommandName = outpostpath.UninstallSubcommand
	uninstallUsage       = "Usage: outpost uninstall"
)

func UninstallCommand(thisMachine func() (outpostservice.Host, error)) cli.Command {
	return cli.Command{
		Name:    uninstallCommandName,
		Summary: "remove the Outpost, its service and what customcode wrote on this Machine; Harness logins stay",
		Run: func(args []string, stdout, stderr io.Writer) int {
			return uninstall(thisMachine, args, stdout, stderr)
		},
	}
}

func uninstall(thisMachine func() (outpostservice.Host, error), args []string, stdout, stderr io.Writer) int {
	if len(args) != 0 {
		_, _ = fmt.Fprintln(stderr, uninstallUsage)
		return usageExitCode
	}
	host, err := thisMachine()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "outpost: %v\n", err)
		return failureExitCode
	}
	ctx := context.Background()
	exitCode := 0

	tunnel := outposttunnel.Uninstall(ctx, host.HomeDirectory, os.Environ())
	if tunnel.Failure != nil {
		_, _ = fmt.Fprintf(stderr, "outpost: the Editor Tunnel's service may still be installed; remove it with `code tunnel service uninstall`:\n%v\n", tunnel.Failure)
		exitCode = failureExitCode
	}
	removal, err := outpostservice.Remove(ctx, host)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "outpost: the service file could not be removed: %v\n", err)
		exitCode = failureExitCode
	}
	report, err := outpostuninstall.RemoveFiles(host.HomeDirectory)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "outpost: not everything could be removed; run the command again after fixing the cause:\n%v\n", err)
		exitCode = failureExitCode
	}
	if tunnel.HadState {
		_, _ = fmt.Fprintln(stdout, "Tore down the Editor Tunnel: its service, its registration and its GitHub login, and the VS Code CLI if customcode downloaded it.")
	}
	reportRemoval(removal, report, host.Username, stdout)
	if removal.SwitchedLingeringOn {
		if err := outpostservice.SwitchLingeringOff(ctx, host); err != nil {
			_, _ = fmt.Fprintf(stderr, "outpost: lingering could not be switched off again for %s; do it with:\n  %s\n",
				host.Username, outpostservice.DisableLingeringCommand(host.Username))
			exitCode = failureExitCode
		}
	}
	outpostservice.Stop(ctx, host, removal.Supervisor)
	return exitCode
}

func reportRemoval(removal outpostservice.Removal, report outpostuninstall.Report, username string, stdout io.Writer) {
	if report.OutpostDirectoryExisted {
		_, _ = fmt.Fprintf(stdout, "Removed %s with the Outpost and its credential.\n", outpostpath.DirectoryTilde)
	}
	for _, configDir := range report.ConfigDirs {
		reportConfigDir(configDir, stdout)
	}
	for _, link := range report.Links {
		reportLink(link, stdout)
	}
	reportService(removal, username, stdout)
}

func reportConfigDir(configDir outpostuninstall.ConfigDir, stdout io.Writer) {
	label, target := configDir.Harness.Label, configDir.Harness.ConfigDirTargetTilde
	switch {
	case !configDir.Existed, configDir.Failed:
	case configDir.NoManifest:
		_, _ = fmt.Fprintf(stdout, "Left the %s Config Dir %s untouched: it holds no %s, the list of what customcode wrote into it.\n",
			label, target, outpostpath.ManifestFilename)
	case len(configDir.LeftTilde) == 0:
		_, _ = fmt.Fprintf(stdout, "Removed the %s Config Dir %s.\n", label, target)
	default:
		_, _ = fmt.Fprintf(stdout, "Removed what customcode wrote into the %s Config Dir %s. customcode did not write these, so they stayed:\n  %s\n",
			label, target, strings.Join(configDir.LeftTilde, "\n  "))
	}
}

func reportLink(link outpostuninstall.Link, stdout io.Writer) {
	if link.Removed {
		_, _ = fmt.Fprintf(stdout, "Removed the link %s.\n", link.PathTilde)
	}
	if link.RestoredFromTilde != "" {
		_, _ = fmt.Fprintf(stdout, "Put %s back as %s.\n", link.RestoredFromTilde, link.PathTilde)
	}
	if link.BlockedAsideTilde != "" {
		_, _ = fmt.Fprintf(stdout, "%s stayed where it is, because %s is not a link customcode made.\n", link.BlockedAsideTilde, link.PathTilde)
	}
	if len(link.OtherAsidesTilde) != 0 {
		_, _ = fmt.Fprintf(stdout, "These were renamed aside by customcode and stayed:\n  %s\n", strings.Join(link.OtherAsidesTilde, "\n  "))
	}
	if link.MergedSettingsGone {
		_, _ = fmt.Fprintf(stdout, "Removed %s: it held nothing but the keys customcode merged into it.\n", link.MergedSettingsTilde)
	}
	if len(link.MergedSettingsKeys) != 0 {
		_, _ = fmt.Fprintf(stdout, "%s keeps the keys customcode merged into it, because they cannot be told apart from your own edits: %s\n",
			link.MergedSettingsTilde, strings.Join(link.MergedSettingsKeys, ", "))
	}
}

func reportService(removal outpostservice.Removal, username string, stdout io.Writer) {
	switch removal.Supervisor {
	case outpostservice.Systemd:
		lingering := "Lingering stays as it is."
		if removal.SwitchedLingeringOn {
			lingering = fmt.Sprintf("Lingering is switched off again for %s: it was off before customcode was installed.", username)
		}
		_, _ = fmt.Fprintf(stdout, "Removed the systemd user service %s; stopping it now. %s\n", outpostservice.SystemdUnitName, lingering)
	case outpostservice.Launchd:
		_, _ = fmt.Fprintf(stdout, "Removed the LaunchAgent %s; stopping it now.\n", outpostservice.LaunchAgentLabel)
	default:
		_, _ = fmt.Fprintln(stdout, "No systemd user session or launchd was found, so no service was stopped. An Outpost started in the foreground runs until you stop it.")
	}
}
