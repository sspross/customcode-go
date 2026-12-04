package wire

import "encoding/json"

type Ping struct {
	TS json.RawMessage `json:"ts"`
}

func (Ping) Type() string { return "ping" }

func init() { register[Ping]() }
