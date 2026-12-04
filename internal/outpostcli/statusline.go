package outpostcli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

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
}

func statuslineCommandOfThisProcess() cli.Command {
	return StatuslineCommand(StatuslineProcess{
		Stdin:         os.Stdin,
		HomeDirectory: os.UserHomeDir,
		Getenv:        os.Getenv,
		StartSender:   startDetachedSender,
	})
}

type statuslineCall struct {
	harnessKey string
	sends      bool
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
			payload, _ := io.ReadAll(io.LimitReader(process.Stdin, statusline.MaxPayloadBytes))
			report := process.reportOf(call.harnessKey, payload, home)
			reporting := hasDestination && report != nil && len(report) <= statusline.MaxReportBytes
			if reporting {
				_ = process.StartSender(call.harnessKey, report)
			}
			_, _ = fmt.Fprintln(stdout, statusline.Line(payload, home, reporting))
			return 0
		},
	}
}

func (process StatuslineProcess) reportOf(harnessKey string, payload []byte, homeDirectory string) []byte {
	machine := statusline.Machine{Getenv: process.Getenv, HomeDirectory: homeDirectory}
	if harnessKey == harness.ClaudeCode.Key {
		var weeklyScoped []statusline.ScopedWindow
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
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return statuslineCall{}, false
	}
	named, known := harness.ByKey(*harnessKey)
	return statuslineCall{harnessKey: *harnessKey, sends: *sends}, known && named.HasTelemetryReporter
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
