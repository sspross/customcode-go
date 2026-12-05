package wire

type Upgrade struct {
	URL     string `json:"url"`
	SHA256  string `json:"sha256"`
	Version string `json:"version"`
	Retry   bool   `json:"retry,omitempty"`
}

func (Upgrade) Type() string { return "upgrade" }

func init() { register[Upgrade]() }
