package protocol

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Client -> server messages.
//
// Every message is wrapped in an envelope:
//
//	{"type":"join","data":{"name":"Papa"}}
//	{"type":"input","data":{"dx":1,"dy":0}}
//
// To add a command: write its struct, then add one line to the registry.

// ErrUnknownType is returned when a message type is not in the registry.
var ErrUnknownType = errors.New("protocol: unknown message type")

// Envelope is the outer shape of every client message.
// Data is kept raw until we know which struct to decode it into.
type Envelope struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

// Attack asks to hit a target (a monster ID like "m1").
type Attack struct {
	Target string `json:"target"`
}

// Cast asks to use a class ability (optionally targeting a monster ID).
type Cast struct {
	Ability string `json:"ability"`
	Target  string `json:"target,omitempty"`
}

// Join is the first message a client sends, exactly once.
type Join struct {
	Name  string `json:"name"`
	Class string `json:"class"` // "warrior", "mage"; empty = default class
}

// Input is the movement intent, sent when the direction changes.
type Input struct {
	DX float64 `json:"dx"`
	DY float64 `json:"dy"`
}

// registry maps a message type to a function creating an empty struct for it.
var registry = map[string]func() any{
	TypeJoin:   func() any { return &Join{} },
	TypeInput:  func() any { return &Input{} },
	TypeAttack: func() any { return &Attack{} },
	TypeCast:   func() any { return &Cast{} },
}

// DecodeClient parses a raw client message and returns a pointer to the
// matching struct (*Join, *Input, ...).
func DecodeClient(raw []byte) (any, error) {
	var env Envelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("protocol: bad envelope: %w", err)
	}
	newMsg, ok := registry[env.Type]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownType, env.Type)
	}
	msg := newMsg()
	if len(env.Data) > 0 {
		if err := json.Unmarshal(env.Data, msg); err != nil {
			return nil, fmt.Errorf("protocol: bad %s data: %w", env.Type, err)
		}
	}
	return msg, nil
}
