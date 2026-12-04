package wire

type Drop struct {
	DropID     string `json:"drop_id"`
	TerminalID uint32 `json:"terminal_id"`
	URL        string `json:"url"`
	Dir        string `json:"dir"`
	Name       string `json:"name"`
}

func (Drop) Type() string { return "drop" }

func init() { register[Drop]() }
