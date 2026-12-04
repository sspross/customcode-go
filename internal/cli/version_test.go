package cli_test

import (
	"bytes"
	"testing"

	"github.com/sspross/customcode-go/internal/cli"
)

func TestVersionCommandPrintsTheDefaultVersionOfAnUnstampedBuild(t *testing.T) {
	var stdout, stderr bytes.Buffer

	exitCode := cli.Run("tool", []cli.Command{cli.VersionCommand()}, []string{"version"}, &stdout, &stderr)

	if exitCode != 0 {
		t.Fatalf("exit code = %d, want 0", exitCode)
	}
	if stdout.String() != "dev\n" {
		t.Fatalf("stdout = %q, want %q", stdout.String(), "dev\n")
	}
}
