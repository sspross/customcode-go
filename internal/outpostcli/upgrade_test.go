package outpostcli_test

import (
	"bytes"
	"testing"

	"github.com/sspross/customcode-go/internal/cli"
	"github.com/sspross/customcode-go/internal/outpostcli"
	"github.com/sspross/customcode-go/internal/version"
)

func TestSelfTestExitsZeroAndNamesTheVersionOnAMachineThatRunsShells(t *testing.T) {
	var stdout, stderr bytes.Buffer

	exitCode := cli.Run("outpost", outpostcli.Commands(), []string{"self-test"}, &stdout, &stderr)

	if exitCode != 0 || stdout.String() != version.Version+" ok\n" {
		t.Fatalf("exit code %d, stdout %q, stderr %q", exitCode, stdout.String(), stderr.String())
	}
}
