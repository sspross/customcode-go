package wire

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
)

type Message interface {
	Type() string
}

type Unknown struct {
	TypeName string `json:"-"`
}

func (u Unknown) Type() string { return u.TypeName }

var (
	ErrMalformed      = errors.New("wire: text frame is not a JSON object")
	ErrInvalidMessage = errors.New("wire: fields do not fit the message type")
)

var decoders = map[string]func(data []byte) (Message, error){}

func register[M Message]() {
	var zero M
	decoders[zero.Type()] = func(data []byte) (Message, error) {
		var message M
		if err := json.Unmarshal(data, &message); err != nil {
			return nil, err
		}
		return message, nil
	}
}

func KnownTypes() []string {
	return slices.Sorted(maps.Keys(decoders))
}

func Decode(data []byte) (Message, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrMalformed, err)
	}
	if fields == nil {
		return nil, ErrMalformed
	}
	var typeName string
	if err := json.Unmarshal(fields["type"], &typeName); err != nil {
		return Unknown{}, nil
	}
	decode, known := decoders[typeName]
	if !known {
		return Unknown{TypeName: typeName}, nil
	}
	message, err := decode(data)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %v", ErrInvalidMessage, typeName, err)
	}
	return message, nil
}

func Encode(message Message) ([]byte, error) {
	typeName, err := json.Marshal(message.Type())
	if err != nil {
		return nil, err
	}
	body, err := json.Marshal(message)
	if err != nil {
		return nil, err
	}
	encoded := append([]byte(`{"type":`), typeName...)
	if string(body) != "{}" {
		encoded = append(encoded, ',')
	}
	return append(encoded, body[1:]...), nil
}
