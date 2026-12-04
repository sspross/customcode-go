package wire

type Resume struct {
	TerminalID uint32 `json:"terminal_id"`
}

func (Resume) Type() string { return "resume" }

func init() { register[Resume]() }
