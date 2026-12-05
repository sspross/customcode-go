package outpostcli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/sspross/customcode-go/internal/cli"
	"github.com/sspross/customcode-go/internal/harness"
	"github.com/sspross/customcode-go/internal/outpost"
	"github.com/sspross/customcode-go/internal/outpostpath"
	"github.com/sspross/customcode-go/internal/setting"
	"github.com/sspross/customcode-go/internal/statusline"
)

var (
	reporterHarnessSetting = setting.Setting{
		Flag:     outpostpath.ReporterHarnessFlag,
		Required: true,
		Help:     "key of the Harness whose status line is printed: " + strings.Join(reportingHarnessKeys(), " or "),
	}
	detachedSendSetting = setting.Setting{Flag: "send", Switch: true, Internal: true}
	reportServerSetting = setting.Setting{
		EnvVar: statusline.ServerURLVariable,
		Help: "URL of the server the report is sent to; customcode sets it in every Terminal, " +
			"and without it nothing is sent",
	}
	reportTokenSetting = setting.Setting{
		EnvVar: statusline.TerminalTokenVariable,
		Help: "token that names the Terminal the report belongs to; customcode sets it in every Terminal, " +
			"and without it nothing is sent",
	}
)

type StatuslineProcess struct {
	Stdin                    io.Reader
	HomeDirectory            func() (string, error)
	Getenv                   func(string) string
	StartSender              func(harnessKey string, report []byte) error
	ClaudeWeeklyScopedLimits func() []statusline.ScopedWindow
	Now                      func() time.Time
	StartClaudeUsageRefresh  func() error
	ClaudeUsageClient        func() (*http.Client, error)
	EnrolledEndpoints        func() []string
}

func statuslineCommandOfThisProcess() cli.Command {
	return StatuslineCommand(StatuslineProcess{
		Stdin:                   os.Stdin,
		HomeDirectory:           os.UserHomeDir,
		Getenv:                  os.Getenv,
		StartSender:             startDetachedSender,
		Now:                     time.Now,
		StartClaudeUsageRefresh: startDetachedClaudeUsageRefresh,
		ClaudeUsageClient:       statusline.ClaudeUsageClient,
	})
}

type statuslineCall struct {
	harnessKey     string
	sends          bool
	refreshesUsage bool
}

func StatuslineCommand(process StatuslineProcess) cli.Command {
	command := cli.Command{
		Name:    outpostpath.ReporterSubcommand,
		Summary: "print a Harness's status line from the payload on stdin; a Harness runs this, not a person",
		Settings: []setting.Setting{
			reporterHarnessSetting, detachedSendSetting, usageRefreshSetting, reportServerSetting, reportTokenSetting,
		},
	}
	command.Run = func(args []string, stdout, stderr io.Writer) int {
		return process.printStatusline(command.Flags(programName, io.Discard), args, stdout, stderr)
	}
	return command
}

func (process StatuslineProcess) printStatusline(flags *setting.Flags, args []string, stdout, stderr io.Writer) int {
	call, valid := statuslineCallOf(flags, args)
	if !valid {
		_, _ = fmt.Fprintln(stderr, statuslineUsage())
		return usageExitCode
	}
	home, _ := process.HomeDirectory()
	destination, hasDestination := statusline.DestinationOf(process.Getenv, process.enrolledEndpointsOn(home))
	if call.sends {
		if report, err := io.ReadAll(io.LimitReader(process.Stdin, statusline.MaxReportBytes)); err == nil && hasDestination {
			_ = destination.Send(context.Background(), report)
		}
		return 0
	}
	claudeUsage := process.claudeUsageOn(home)
	if call.refreshesUsage {
		if client, err := process.usageClientOf(call.harnessKey); err == nil {
			_ = claudeUsage.Refresh(context.Background(), client)
		}
		return 0
	}
	payload, _ := io.ReadAll(io.LimitReader(process.Stdin, statusline.MaxPayloadBytes))
	report := process.reportOf(call.harnessKey, payload, claudeUsage)
	reporting := hasDestination && report != nil && len(report) <= statusline.MaxReportBytes
	if reporting {
		_ = process.StartSender(call.harnessKey, report)
	}
	if hasDestination && call.harnessKey == harness.ClaudeCode.Key && process.StartClaudeUsageRefresh != nil && claudeUsage.ClaimRefresh() {
		_ = process.StartClaudeUsageRefresh()
	}
	_, _ = fmt.Fprintln(stdout, statusline.Line(payload, home, reporting))
	return 0
}

func (process StatuslineProcess) enrolledEndpointsOn(homeDirectory string) []string {
	if process.EnrolledEndpoints != nil {
		return process.EnrolledEndpoints()
	}
	configPath, err := outpost.ConfigPath(process.Getenv, homeDirectory)
	if err != nil {
		return nil
	}
	config, err := outpost.LoadConfig(configPath)
	if err != nil {
		return nil
	}
	return config.Endpoints
}

var errNoUsageToRefresh = errors.New("statusline: no usage to refresh")

func (process StatuslineProcess) claudeUsageOn(homeDirectory string) statusline.ClaudeUsage {
	now := time.Now
	if process.Now != nil {
		now = process.Now
	}
	return statusline.ClaudeUsage{Machine: statusline.Machine{Getenv: process.Getenv, HomeDirectory: homeDirectory}, Now: now()}
}

func (process StatuslineProcess) usageClientOf(harnessKey string) (*http.Client, error) {
	if harnessKey != harness.ClaudeCode.Key || process.ClaudeUsageClient == nil {
		return nil, errNoUsageToRefresh
	}
	return process.ClaudeUsageClient()
}

func (process StatuslineProcess) reportOf(harnessKey string, payload []byte, claudeUsage statusline.ClaudeUsage) []byte {
	machine := claudeUsage.Machine
	if harnessKey == harness.ClaudeCode.Key {
		weeklyScoped := claudeUsage.CachedWeeklyScopedLimits()
		if process.ClaudeWeeklyScopedLimits != nil {
			weeklyScoped = process.ClaudeWeeklyScopedLimits()
		}
		return statusline.ClaudeReport(payload, machine, weeklyScoped)
	}
	if harnessKey == harness.Antigravity.Key {
		return statusline.AntigravityReport(payload, machine)
	}
	return nil
}

func statuslineCallOf(flags *setting.Flags, args []string) (statuslineCall, bool) {
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return statuslineCall{}, false
	}
	harnessKey := flags.String(reporterHarnessSetting)
	named, known := harness.ByKey(harnessKey)
	return statuslineCall{
		harnessKey:     harnessKey,
		sends:          flags.Bool(detachedSendSetting),
		refreshesUsage: flags.Bool(usageRefreshSetting),
	}, known && named.HasTelemetryReporter
}

func reportingHarnessKeys() []string {
	var reportingKeys []string
	for _, candidate := range harness.All() {
		if candidate.HasTelemetryReporter {
			reportingKeys = append(reportingKeys, candidate.Key)
		}
	}
	return reportingKeys
}

func statuslineUsage() string {
	return fmt.Sprintf("Usage: outpost %s --%s %s", outpostpath.ReporterSubcommand, outpostpath.ReporterHarnessFlag, strings.Join(reportingHarnessKeys(), "|"))
}
