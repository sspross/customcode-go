package wire_test

import (
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

func TestRepoStatusGolden(t *testing.T) {
	assertGolden(t, wire.RepoStatus{RequestID: "3f2a9c", Dir: "~/projects/demo", IncludeGitHub: true})
}
