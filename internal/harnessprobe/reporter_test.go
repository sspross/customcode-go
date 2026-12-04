package harnessprobe_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sspross/customcode-go/internal/harnessprobe"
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
