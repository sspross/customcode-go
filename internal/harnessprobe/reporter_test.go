package harnessprobe_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/harnessprobe"
	"github.com/sspross/customcode-go/internal/wire"
)

func TestTheLoginShellIsAskedOnceAndEveryReportProbesAgain(t *testing.T) {
	tools := t.TempDir()
	asked := filepath.Join(t.TempDir(), "asked")
	shell := fakeShell(t, "echo asked >> "+asked+"\nPATH="+tools+":/usr/bin:/bin\nexport PATH\n/bin/sh -c \"$4\"\n")
	reporter := harnessprobe.NewReporter(harnessprobe.ReporterOptions{
		Environ: func() []string { return environmentOf(t.TempDir(), shell) },
	})

	before := reporter.Tools(context.Background())
	fakeCLI(t, tools, "pi", `echo 1.6.1`)
	after := reporter.Tools(context.Background())

	if before.Pi != nil || after.Pi == nil || *after.Pi != "1.6.1" {
		t.Fatalf("pi before = %v, after = %v; want absent, then 1.6.1 once it is installed", before.Pi, after.Pi)
	}
	lines, err := os.ReadFile(asked)
	if err != nil {
		t.Fatal(err)
	}
	if count := strings.Count(string(lines), "asked"); count != 1 {
		t.Fatalf("the login shell was started %d times; want once", count)
	}
}

func TestAReportCarriesTheConfigStatesReadForThatReport(t *testing.T) {
	shell := fakeShell(t, "PATH=/usr/bin:/bin\nexport PATH\n/bin/sh -c \"$4\"\n")
	applied := "309373cf010653e4efbd1e694f251a74856238b9559adfa6a5637a6f5d95b32c"
	states := wire.ConfigStates{"claude": {}}
	reporter := harnessprobe.NewReporter(harnessprobe.ReporterOptions{
		Environ: func() []string { return environmentOf(t.TempDir(), shell) },
		Config:  func() wire.ConfigStates { return states },
	})

	before := reporter.Tools(context.Background())
	states = wire.ConfigStates{"claude": {Hash: &applied}}
	after := reporter.Tools(context.Background())

	if len(before.Config) != 1 || before.Config["claude"].Hash != nil {
		t.Fatalf("config before = %+v; want claude with no hash", before.Config)
	}
	if after.Config["claude"].Hash == nil || *after.Config["claude"].Hash != applied {
		t.Fatalf("config after = %+v; want claude's applied hash", after.Config)
	}
}
