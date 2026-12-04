package wire

type Pause struct {
	TerminalID uint32 `json:"terminal_id"`
}

func (Pause) Type() string { return "pause" }

func init() { register[Pause]() }
