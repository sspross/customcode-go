package wire

type Spawn struct {
	TerminalID      uint32            `json:"terminal_id"`
	Dir             string            `json:"dir"`
	Env             map[string]string `json:"env"`
	Cols            int               `json:"cols"`
	Rows            int               `json:"rows"`
	ScrollbackBytes int               `json:"scrollback_bytes"`
}

func (Spawn) Type() string { return "spawn" }

func init() { register[Spawn]() }
