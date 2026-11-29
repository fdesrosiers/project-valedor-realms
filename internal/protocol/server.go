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
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	Color string  `json:"color"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	HP    int     `json:"hp"`
	MaxHP int     `json:"maxHp"`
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
