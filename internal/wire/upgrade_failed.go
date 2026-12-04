package wire

type UpgradeFailed struct {
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
	Error   string `json:"error"`
}

func (UpgradeFailed) Type() string { return "upgrade_failed" }

func init() { register[UpgradeFailed]() }
