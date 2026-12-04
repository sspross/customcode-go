package wire

import "encoding/json"

type Pong struct {
	TS json.RawMessage `json:"ts"`
}

func (Pong) Type() string { return "pong" }

func init() { register[Pong]() }
