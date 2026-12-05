package telemetry

import (
	"time"

	"github.com/sspross/customcode-go/internal/terminaltoken"
)

func UseClock(tokens *terminaltoken.Index, now func() time.Time) {
	snapshotsOf(tokens).now = now
}
