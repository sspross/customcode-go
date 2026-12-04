package wire_test

import (
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

func TestUpgradeFailedGolden(t *testing.T) {
	assertGolden(t, wire.UpgradeFailed{
		Version: "1.5.0",
		SHA256:  "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08",
		Error:   "the downloaded build has another SHA-256 than the one announced",
	})
}
