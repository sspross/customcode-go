package wire

type DropResult struct {
	DropID     string `json:"drop_id"`
	TerminalID uint32 `json:"terminal_id"`
	OK         bool   `json:"ok"`
	Path       string `json:"path,omitempty"`
	Error      string `json:"error,omitempty"`
}

func (DropResult) Type() string { return "drop_result" }

func init() { register[DropResult]() }
