package wire

type Exit struct {
	TerminalID uint32 `json:"terminal_id"`
	ExitCode   *int   `json:"exit_code"`
}

func (Exit) Type() string { return "exit" }

func init() { register[Exit]() }
