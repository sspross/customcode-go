package wire

const (
	EditorTunnelEnable  = "enable"
	EditorTunnelRestart = "restart"
	EditorTunnelDisable = "disable"
)

type EditorTunnel struct {
	Action string `json:"action"`
	Name   string `json:"name,omitempty"`
}

func (EditorTunnel) Type() string { return "editor_tunnel" }

func init() { register[EditorTunnel]() }
