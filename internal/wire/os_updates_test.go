package wire_test

import (
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

func TestOSUpdatesGolden(t *testing.T) {
	assertGolden(t, wire.OSUpdates{PendingCount: 12, RebootRequired: true, RebootRequiredPackages: []string{"linux-image-6.8.0-45", "libc6"}})
}
