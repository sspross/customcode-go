package wire

type Tools struct {
	Claude   *string `json:"claude"`
	Pi       *string `json:"pi"`
	Opencode *string `json:"opencode"`
	Codex    *string `json:"codex"`
	Agy      *string `json:"agy"`
	GH       *string `json:"gh"`
}

func (Tools) Type() string { return "tools" }

func init() { register[Tools]() }
