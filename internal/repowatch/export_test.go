package repowatch

import (
	"time"

	"github.com/sspross/customcode-go/internal/outposthub"
)

func UseClock(hub *outposthub.Hub, now func() time.Time) {
	watcherOf(hub).now = now
}
