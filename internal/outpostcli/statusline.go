package outpostcli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/sspross/customcode-go/internal/cli"
	"github.com/sspross/customcode-go/internal/harness"
	"github.com/sspross/customcode-go/internal/outpostpath"
	"github.com/sspross/customcode-go/internal/statusline"
)

const statuslineSendFlag = "send"

type StatuslineProcess struct {
	Stdin                    io.Reader
	HomeDirectory            func() (string, error)
	Getenv                   func(string) string
	StartSender              func(harnessKey string, report []byte) error
	ClaudeWeeklyScopedLimits func() []statusline.ScopedWindow
	Now                      func() time.Time
	StartClaudeUsageRefresh  func() error
	ClaudeUsageClient        func() (*http.Client, error)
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
	return cli.Command{
		Name:    outpostpath.ReporterSubcommand,
		Summary: "print a Harness's status line from the payload on stdin; a Harness runs this, not a person",
		Run: func(args []string, stdout, stderr io.Writer) int {
			call, valid := statuslineCallOf(args)
			if !valid {
				_, _ = fmt.Fprintln(stderr, statuslineUsage())
				return usageExitCode
			}
			destination, hasDestination := statusline.DestinationOf(process.Getenv)
			if call.sends {
				if report, err := io.ReadAll(io.LimitReader(process.Stdin, statusline.MaxReportBytes)); err == nil && hasDestination {
					_ = destination.Send(context.Background(), report)
				}
				return 0
			}
			home, _ := process.HomeDirectory()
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
		},
	}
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

func statuslineCallOf(args []string) (statuslineCall, bool) {
	flags := flag.NewFlagSet(outpostpath.ReporterSubcommand, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	harnessKey := flags.String(outpostpath.ReporterHarnessFlag, "", "")
	sends := flags.Bool(statuslineSendFlag, false, "")
	refreshesUsage := flags.Bool(statuslineRefreshUsageFlag, false, "")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return statuslineCall{}, false
	}
	named, known := harness.ByKey(*harnessKey)
	return statuslineCall{harnessKey: *harnessKey, sends: *sends, refreshesUsage: *refreshesUsage}, known && named.HasTelemetryReporter
}

func statuslineUsage() string {
	var reportingKeys []string
	for _, candidate := range harness.All() {
		if candidate.HasTelemetryReporter {
			reportingKeys = append(reportingKeys, candidate.Key)
		}
	}
	return fmt.Sprintf("Usage: outpost %s --%s %s", outpostpath.ReporterSubcommand, outpostpath.ReporterHarnessFlag, strings.Join(reportingKeys, "|"))
}
