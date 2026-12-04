package wire

import "encoding/json"

type Hello struct {
	Credential string         `json:"credential"`
	Hostname   string         `json:"hostname"`
	Terminals  HelloTerminals `json:"terminals"`
	Version    string         `json:"version,omitempty"`
	OS         string         `json:"os,omitempty"`
	Arch       string         `json:"arch,omitempty"`
	SHA256     string         `json:"sha256,omitempty"`
	Config     ConfigStates   `json:"config,omitempty"`
}

type HelloTerminals []HelloTerminal

type HelloTerminal struct {
	TerminalID uint32 `json:"terminal_id"`
	Alive      bool   `json:"alive"`
	ExitCode   *int   `json:"exit_code,omitempty"`
}

func (Hello) Type() string { return "hello" }

func (terminals HelloTerminals) MarshalJSON() ([]byte, error) {
	if terminals == nil {
		return []byte("[]"), nil
	}
	return json.Marshal([]HelloTerminal(terminals))
}

func init() { register[Hello]() }
