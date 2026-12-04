package wire

type Attach struct {
	TerminalID uint32 `json:"terminal_id"`
}

func (Attach) Type() string { return "attach" }

func init() { register[Attach]() }
