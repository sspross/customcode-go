package wire

type SpawnResult struct {
	TerminalID uint32 `json:"terminal_id"`
	OK         bool   `json:"ok"`
	Error      string `json:"error,omitempty"`
}

func (SpawnResult) Type() string { return "spawn_result" }

func init() { register[SpawnResult]() }
