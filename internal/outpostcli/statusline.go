package outpostcli

import (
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

func statuslineCommandOfThisProcess() cli.Command {
	return StatuslineCommand(os.Stdin, os.UserHomeDir)
}

func StatuslineCommand(stdin io.Reader, homeDirectory func() (string, error)) cli.Command {
	return cli.Command{
		Name:    outpostpath.ReporterSubcommand,
		Summary: "print a Harness's status line from the payload on stdin; a Harness runs this, not a person",
		Run: func(args []string, stdout, stderr io.Writer) int {
			if !namesReportingHarness(args) {
				_, _ = fmt.Fprintln(stderr, statuslineUsage())
				return usageExitCode
			}
			home, _ := homeDirectory()
			payload, _ := io.ReadAll(io.LimitReader(stdin, statusline.MaxPayloadBytes))
			_, _ = fmt.Fprintln(stdout, statusline.Line(payload, home))
			return 0
		},
	}
}

func namesReportingHarness(args []string) bool {
	flags := flag.NewFlagSet(outpostpath.ReporterSubcommand, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	harnessKey := flags.String(outpostpath.ReporterHarnessFlag, "", "")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return false
	}
	named, known := harness.ByKey(*harnessKey)
	return known && named.HasTelemetryReporter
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
