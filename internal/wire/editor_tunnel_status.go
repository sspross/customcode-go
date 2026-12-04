package wire

const (
	EditorTunnelOff           = "off"
	EditorTunnelInstalling    = "installing"
	EditorTunnelAwaitingLogin = "awaiting_login"
	EditorTunnelRunning       = "running"
	EditorTunnelFailed        = "failed"
)

type EditorTunnelStatus struct {
	State           string `json:"state"`
	DeviceCode      string `json:"device_code,omitempty"`
	VerificationURL string `json:"verification_url,omitempty"`
	Error           string `json:"error,omitempty"`
}

func (EditorTunnelStatus) Type() string { return "editor_tunnel_status" }

func init() { register[EditorTunnelStatus]() }

func IsEditorTunnelState(state string) bool {
	switch state {
	case EditorTunnelOff, EditorTunnelInstalling, EditorTunnelAwaitingLogin, EditorTunnelRunning, EditorTunnelFailed:
		return true
	}
	return false
}
