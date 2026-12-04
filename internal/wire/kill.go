package wire

type Kill struct {
	TerminalID uint32 `json:"terminal_id"`
}

func (Kill) Type() string { return "kill" }

func init() { register[Kill]() }
