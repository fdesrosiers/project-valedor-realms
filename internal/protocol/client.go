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
//	{"type":"input","data":{"seq":7,"dx":1,"dy":0}}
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

// Cast asks to use a class ability. Target is a monster ID for damage
// abilities, a player ID (or empty for self) for heals.
type Cast struct {
	Ability string `json:"ability"`
	Target  string `json:"target,omitempty"`
}

// Join is the first message a client sends, exactly once.
type Join struct {
	Name  string `json:"name"`
	Class string `json:"class"` // "warrior", "mage"; empty = default class
}

// Input asks to move one simulation step in a direction. The client sends one
// per step while moving, and nothing when standing still. Seq grows by one each
// time; the server echoes the last one it applied in PlayerState.InputSeq.
type Input struct {
	Seq uint64  `json:"seq"`
	DX  float64 `json:"dx"`
	DY  float64 `json:"dy"`
}

// PartyInvite asks to invite another player (by ID) to your party.
type PartyInvite struct {
	Target string `json:"target"`
}

// PartyAccept, PartyDecline and PartyLeave carry no data.
type (
	PartyAccept  struct{}
	PartyDecline struct{}
	PartyLeave   struct{}
)

// Pickup asks to pick up a loot bag lying on the ground.
type Pickup struct {
	Loot string `json:"loot"`
}

// UseItem uses the item at an index of the bag (drink or equip).
type UseItem struct {
	Index int `json:"index"`
}

// Unequip moves an equipped item ("weapon", "armor", "trinket") to the bag.
type Unequip struct {
	Slot string `json:"slot"`
}

// QuestAccept asks to start a quest offered by a nearby NPC.
type QuestAccept struct {
	Quest string `json:"quest"`
}

// QuestComplete asks to turn in a finished quest to its (nearby) NPC.
type QuestComplete struct {
	Quest string `json:"quest"`
}

// QuestAbandon asks to drop an active quest (works anywhere).
type QuestAbandon struct {
	Quest string `json:"quest"`
}

// registry maps a message type to a function creating an empty struct for it.
var registry = map[string]func() any{
	TypeJoin:          func() any { return &Join{} },
	TypeInput:         func() any { return &Input{} },
	TypeAttack:        func() any { return &Attack{} },
	TypeCast:          func() any { return &Cast{} },
	TypePartyInvite:   func() any { return &PartyInvite{} },
	TypePartyAccept:   func() any { return &PartyAccept{} },
	TypePartyDecline:  func() any { return &PartyDecline{} },
	TypePartyLeave:    func() any { return &PartyLeave{} },
	TypePickup:        func() any { return &Pickup{} },
	TypeUseItem:       func() any { return &UseItem{} },
	TypeUnequip:       func() any { return &Unequip{} },
	TypeQuestAccept:   func() any { return &QuestAccept{} },
	TypeQuestComplete: func() any { return &QuestComplete{} },
	TypeQuestAbandon:  func() any { return &QuestAbandon{} },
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
