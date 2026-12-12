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
	TypeCast         = "cast"
	TypeDamage       = "damage"
	TypeHeal         = "heal"
	TypeAbilityCast  = "ability_cast"
	TypeActionFailed = "action_failed"
	TypeLevelUp      = "level_up"
)

type AbilityInfo struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Kind     string  `json:"kind"`
	ManaCost int     `json:"manaCost"`
	Cooldown float64 `json:"cooldown"`
	Range    float64 `json:"range"`
	Power    int     `json:"power"`
}

type Welcome struct {
	Type      string        `json:"type"`
	ID        string        `json:"id"`
	TickRate  int           `json:"tickRate"`
	Map       MapInfo       `json:"map"`
	Abilities []AbilityInfo `json:"abilities,omitempty"`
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
	ID        string             `json:"id"`
	Name      string             `json:"name"`
	Color     string             `json:"color"`
	Class     string             `json:"class"`
	X         float64            `json:"x"`
	Y         float64            `json:"y"`
	HP        int                `json:"hp"`
	MaxHP     int                `json:"maxHp"`
	Mana      int                `json:"mana"`
	MaxMana   int                `json:"maxMana"`
	Level     int                `json:"level"`
	XP        int                `json:"xp"`
	XPNext    int                `json:"xpNext"`
	Cooldowns map[string]float64 `json:"cooldowns,omitempty"`
}

type MonsterState struct {
	ID     string  `json:"id"`
	Kind   string  `json:"kind"`
	Name   string  `json:"name"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	HP     int     `json:"hp"`
	MaxHP  int     `json:"maxHp"`
	Target string  `json:"target,omitempty"` // player the monster is chasing
}

// Damage is broadcast to everyone when an entity takes damage.
type Damage struct {
	Type   string `json:"type"`
	Source string `json:"source"`
	Target string `json:"target"`
	Amount int    `json:"amount"`
	Killed bool   `json:"killed"`
}

// Heal is broadcast when an entity restores health.
type Heal struct {
	Type   string `json:"type"`
	Source string `json:"source"`
	Target string `json:"target"`
	Amount int    `json:"amount"`
}

// AbilityCast is broadcast when a player uses a class ability (for visual effects).
type AbilityCast struct {
	Type    string  `json:"type"`
	Source  string  `json:"source"`
	Ability string  `json:"ability"`
	Kind    string  `json:"kind"`
	Target  string  `json:"target,omitempty"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Range   float64 `json:"range,omitempty"`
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
	ReasonOutOfRange     = "out_of_range"
	ReasonCooldown       = "cooldown"
	ReasonInvalidTarget  = "invalid_target"
	ReasonNotEnoughMana  = "not_enough_mana"
	ReasonUnknownAbility = "unknown_ability"
	ReasonFullHealth     = "full_health"
	ReasonUnknown        = "unknown"
)
