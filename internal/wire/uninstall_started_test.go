package wire_test

import (
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

func TestUninstallStartedGolden(t *testing.T) {
	assertGolden(t, wire.UninstallStarted{})
}
