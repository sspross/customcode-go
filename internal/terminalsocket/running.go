package terminalsocket

import (
	"github.com/sspross/customcode-go/internal/outposthub"
	"github.com/sspross/customcode-go/internal/terminal"
)

func RunningTerminals(hub *outposthub.Hub, terminals *terminal.Registry, machineID int) int {
	connection, connected := hub.Connection(machineID)
	if !connected {
		return 0
	}
	return len(liveTerminalsOver(bindingsOf(hub), terminals, connection))
}

func liveTerminalsOver(bound *bindings, terminals *terminal.Registry, connection *outposthub.Connection) []uint32 {
	var live []uint32
	if !bound.reattachSettledOver(connection) {
		for _, announced := range connection.TerminalsAnnouncedAtHello() {
			if announced.Alive {
				live = append(live, announced.TerminalID)
			}
		}
		return live
	}
	for _, terminalID := range bound.terminalsOf(connection.MachineID()) {
		if runtime, held := terminals.Get(int(terminalID)); held && runtime.Live() {
			live = append(live, terminalID)
		}
	}
	return live
}

func OnTerminalReleased(hub *outposthub.Hub, hook func(machineID int)) {
	bindingsOf(hub).onRelease(hook)
}
