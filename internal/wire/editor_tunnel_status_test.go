package wire_test

import (
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

func TestEditorTunnelStatusGolden(t *testing.T) {
	assertGolden(t, wire.EditorTunnelStatus{
		State:           wire.EditorTunnelAwaitingLogin,
		DeviceCode:      "ABCD-1234",
		VerificationURL: "https://login.example/device",
	})
}

func TestEditorTunnelStatusLeavesOutWhatItsStateDoesNotCarry(t *testing.T) {
	for _, sent := range []struct {
		status wire.EditorTunnelStatus
		want   string
	}{
		{wire.EditorTunnelStatus{State: wire.EditorTunnelOff}, `{"type":"editor_tunnel_status","state":"off"}`},
		{wire.EditorTunnelStatus{State: wire.EditorTunnelInstalling}, `{"type":"editor_tunnel_status","state":"installing"}`},
		{wire.EditorTunnelStatus{State: wire.EditorTunnelRunning}, `{"type":"editor_tunnel_status","state":"running"}`},
		{wire.EditorTunnelStatus{State: wire.EditorTunnelFailed, Error: "the service did not start"},
			`{"type":"editor_tunnel_status","state":"failed","error":"the service did not start"}`},
	} {
		encoded, err := wire.Encode(sent.status)
		if err != nil {
			t.Fatalf("Encode: %v", err)
		}
		if string(encoded) != sent.want {
			t.Errorf("encoded = %s, want %s", encoded, sent.want)
		}
	}
}

func TestOnlyTheFiveStatesAreEditorTunnelStates(t *testing.T) {
	for _, state := range []string{"off", "installing", "awaiting_login", "running", "failed"} {
		if !wire.IsEditorTunnelState(state) {
			t.Errorf("%q is not taken as an Editor Tunnel state", state)
		}
	}
	for _, state := range []string{"", "Running", "paused"} {
		if wire.IsEditorTunnelState(state) {
			t.Errorf("%q is taken as an Editor Tunnel state", state)
		}
	}
}
