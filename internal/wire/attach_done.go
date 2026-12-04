package wire

type AttachDone struct {
	TerminalID uint32 `json:"terminal_id"`
}

func (AttachDone) Type() string { return "attach_done" }

func init() { register[AttachDone]() }
