package wire_test

import (
	"slices"
	"testing"

	"github.com/sspross/customcode-go/internal/wire"
)

func TestEditorTunnelGolden(t *testing.T) {
	assertGolden(t, wire.EditorTunnel{Action: wire.EditorTunnelEnable, Name: "cc-laptop"})
}

func TestEditorTunnelDisableCarriesNoName(t *testing.T) {
	encoded, err := wire.Encode(wire.EditorTunnel{Action: wire.EditorTunnelDisable})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if want := `{"type":"editor_tunnel","action":"disable"}`; string(encoded) != want {
		t.Errorf("encoded = %s, want %s", encoded, want)
	}
}

func TestEditorTunnelActionsAreTheThreeWireWords(t *testing.T) {
	actions := []string{wire.EditorTunnelEnable, wire.EditorTunnelRestart, wire.EditorTunnelDisable}
	if want := []string{"enable", "restart", "disable"}; !slices.Equal(actions, want) {
		t.Errorf("actions = %v, want %v", actions, want)
	}
}
