package terminalsocket

import (
	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/terminal"
)

func RunningTerminals(hub *outposthub.Hub, terminals *terminal.Registry, machineID int) int {
	if _, connected := hub.Connection(machineID); !connected {
		return 0
	}
	running := 0
	for _, terminalID := range bindingsOf(hub).terminalsOf(machineID) {
		if runtime, held := terminals.Get(int(terminalID)); held && runtime.Live() {
			running++
		}
	}
	return running
}

func OnTerminalReleased(hub *outposthub.Hub, hook func(machineID int)) {
	bindingsOf(hub).onRelease(hook)
}
