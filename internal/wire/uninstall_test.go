package wire_test

import (
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

func TestUninstallGolden(t *testing.T) {
	assertGolden(t, wire.Uninstall{})
}
