// Package protocol defines the JSON messages exchanged over the WebSocket.
//
// Client -> server messages (client.go) use an envelope:
//
//	{"type":"join","data":{"name":"Papa"}}
//	{"type":"input","data":{"dx":1,"dy":0}}
//
// Server -> client messages (this file) are flat:
//
//	{"type":"welcome","id":"p1","tickRate":20,"map":{...}}
//	{"type":"state","tick":42,"players":[...],"monsters":[...]}
//	{"type":"player_joined","id":"p2","name":"Fiston"}
//	{"type":"player_left","id":"p2","name":"Fiston"}
package protocol

const (
	TypeJoin         = "join"
	TypeInput        = "input"
	TypeWelcome      = "welcome"
	TypeState        = "state"
	TypePlayerJoined = "player_joined"
	TypePlayerLeft   = "player_left"
	TypeAttack       = "attack"
	TypeDamage       = "damage"
	TypeActionFailed = "action_failed"
	TypeLevelUp      = "level_up"
)

type Welcome struct {
	Type     string  `json:"type"`
	ID       string  `json:"id"`
	TickRate int     `json:"tickRate"`
	Map      MapInfo `json:"map"`
}

type PlayerEvent struct {
	Type string `json:"type"`
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
}

type MapInfo struct {
	Width  int      `json:"width"`
	Height int      `json:"height"`
	Walls  [][2]int `json:"walls"`
}

type State struct {
	Type     string         `json:"type"`
	Tick     uint64         `json:"tick"`
	Players  []PlayerState  `json:"players"`
	Monsters []MonsterState `json:"monsters"`
}

type PlayerState struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Color  string  `json:"color"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	HP     int     `json:"hp"`
	MaxHP  int     `json:"maxHp"`
	Level  int     `json:"level"`
	XP     int     `json:"xp"`
	XPNext int     `json:"xpNext"`
}

type MonsterState struct {
	ID    string  `json:"id"`
	Kind  string  `json:"kind"`
	Name  string  `json:"name"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	HP    int     `json:"hp"`
	MaxHP int     `json:"maxHp"`
}

// Damage is broadcast to everyone when an entity takes damage.
type Damage struct {
	Type   string `json:"type"`
	Source string `json:"source"`
	Target string `json:"target"`
	Amount int    `json:"amount"`
	Killed bool   `json:"killed"`
}

// ActionFailed is sent only to the player whose action was refused.
type ActionFailed struct {
	Type   string `json:"type"`
	Action string `json:"action"` // "attack"
	Reason string `json:"reason"` // "out_of_range", "cooldown", "invalid_target"
}

type LevelUp struct {
	Type  string `json:"type"`
	ID    string `json:"id"`
	Level int    `json:"level"`
}

const (
	ReasonOutOfRange    = "out_of_range"
	ReasonCooldown      = "cooldown"
	ReasonInvalidTarget = "invalid_target"
	ReasonUnknown       = "unknown"
)
