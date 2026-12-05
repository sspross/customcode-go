package wire

const (
	MinWindowCells = 1
	MaxWindowCells = 65535
)

type Resize struct {
	TerminalID uint32 `json:"terminal_id"`
	Cols       int    `json:"cols"`
	Rows       int    `json:"rows"`
}

func (Resize) Type() string { return "resize" }

func init() { register[Resize]() }
