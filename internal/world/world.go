package world

import (
	"errors"
	"fmt"
	"math"
	"sort"
)

type EntityID string

const (
	// PlayerSize is the side of a player's square hitbox, in tiles.
	PlayerSize = 0.8
	// DefaultSpeed is movement speed in tiles per second.
	DefaultSpeed        = 5.0
	PlayerMaxHP         = 100
	half                = PlayerSize / 2
	epsilon             = 1e-6
	AttackRange         = 1.5  // tiles, centre to centre
	AttackCooldown      = 1.5  // seconds between two attacks
	AttackDamage        = 10   // HP removed per hit
	MonsterRespawnDelay = 10.0 // seconds before a dead monster comes back
)

var (
	ErrAttackerNotFound = errors.New("world: attacker not found")
	ErrTargetNotFound   = errors.New("world: target not found")
	ErrOutOfRange       = errors.New("world: target out of range")
	ErrOnCooldown       = errors.New("world: attack on cooldown")
)

var palette = []string{"#e6194b", "#3cb44b", "#4363d8", "#f58231", "#911eb4", "#46f0f0", "#f032e6", "#ffe119"}

// Entity holds what every living thing in the world has in common.
type Entity struct {
	ID    EntityID
	Name  string
	Pos   Vec2
	HP    int
	MaxHP int
}

type Player struct {
	Entity
	Color        string
	input        Vec2 // desired direction, length <= 1
	nextAttackAt float64
	Level        int
	XP           int // total XP earned since level 1
}

type Monster struct {
	Entity
	Kind       string            // "wolf"
	spawn      Vec2              // where it respawns
	dead       bool              // dead monsters are hidden and cannot be attacked
	respawnAt  float64           // world time when it comes back
	ai         aiState           // what the monster is doing
	target     EntityID          // the player it is chasing
	nextBiteAt float64           // world time when it may bite again
	attackers  map[EntityID]bool // players who hit it since it was last at full health
	stats      MonsterStats
}

// MonsterStats is everything that makes one kind of monster different from
// another. It comes from data files, not from code.
type MonsterStats struct {
	Kind         string
	Name         string
	MaxHP        int
	Speed        float64
	BiteDamage   int
	BiteRange    float64
	BiteCooldown float64
	LeashRadius  float64
	XP           int
	RespawnDelay float64
}

// World is the authoritative simulation of one zone.
// It is NOT safe for concurrent use: a single goroutine (the game loop) owns it.
type World struct {
	grid      *Grid
	spawn     Vec2
	speed     float64
	players   map[EntityID]*Player
	monsters  map[EntityID]*Monster
	tick      uint64
	now       float64 // seconds of simulated time since the world started
	events    []any
	nextColor int
	nextMonID int
}

func New(grid *Grid, spawn Vec2) *World {
	return &World{
		grid:     grid,
		spawn:    spawn,
		speed:    DefaultSpeed,
		players:  make(map[EntityID]*Player),
		monsters: make(map[EntityID]*Monster),
	}
}

func (w *World) Grid() *Grid { return w.grid }

// Join adds a player at the spawn point.
func (w *World) Join(id EntityID, name string) (*Player, error) {
	if _, exists := w.players[id]; exists {
		return nil, fmt.Errorf("world: player %q already joined", id)
	}
	p := &Player{
		ID:    id,
		Name:  name,
		Pos:   w.spawn,
		HP:    PlayerMaxHP,
		MaxHP: PlayerMaxHP,
		Color: palette[w.nextColor%len(palette)],
		Level: 1,
	}
	w.nextColor++
	w.players[id] = p
	return p, nil
}

func (w *World) Leave(id EntityID) {
	delete(w.players, id)
}

// Spawn places a monster described by stats at pos, with full health.
func (w *World) Spawn(stats MonsterStats, pos Vec2) EntityID {
	w.nextMonID++
	id := EntityID(fmt.Sprintf("m%d", w.nextMonID))
	w.monsters[id] = &Monster{
		Entity: Entity{
			ID:    id,
			Name:  stats.Name,
			Pos:   pos,
			HP:    stats.MaxHP,
			MaxHP: stats.MaxHP,
		},
		Kind:      stats.Kind,
		spawn:     pos,
		attackers: make(map[EntityID]bool),
		stats:     stats,
	}
	return id
}

// SpawnMonster is a shortcut used by tests: a monster with default stats.
func (w *World) SpawnMonster(kind, name string, pos Vec2, maxHP int) EntityID {
	return w.Spawn(MonsterStats{
		Kind:         kind,
		Name:         name,
		MaxHP:        maxHP,
		Speed:        MonsterSpeed,
		BiteDamage:   BiteDamage,
		BiteRange:    BiteRange,
		BiteCooldown: BiteCooldown,
		LeashRadius:  LeashRadius,
		XP:           KillXP,
		RespawnDelay: MonsterRespawnDelay,
	}, pos)
}

// SetInput records the direction a player wants to move. The client sends
// intent, never positions: the server decides where the player ends up.
func (w *World) SetInput(id EntityID, dir Vec2) bool {
	p, ok := w.players[id]
	if !ok {
		return false
	}
	p.input = dir.ClampLen()
	return true
}

// Tick advances the simulation by dt seconds.
func (w *World) Tick(dt float64) {
	w.tick++
	w.now += dt
	w.respawnMonsters()
	w.updateMonsters(dt)
	for _, p := range w.players {
		if p.input.IsZero() {
			continue
		}
		delta := p.input.Scale(w.speed * dt)
		// Resolve each axis separately so players slide along walls.
		p.Pos = w.moveX(p.Pos, delta.X)
		p.Pos = w.moveY(p.Pos, delta.Y)
	}
}

// Attack makes a player hit a monster. It returns an error, and changes
// nothing, if the attack is not allowed.
func (w *World) Attack(attackerID, targetID EntityID) error {
	p, ok := w.players[attackerID]
	if !ok {
		return ErrAttackerNotFound
	}
	m, ok := w.monsters[targetID]
	if !ok || m.dead {
		return ErrTargetNotFound
	}
	if w.now < p.nextAttackAt {
		return ErrOnCooldown
	}
	if p.Pos.Dist(m.Pos) > AttackRange {
		return ErrOutOfRange
	}

	p.nextAttackAt = w.now + AttackCooldown
	damage := attackDamage(p.Level)
	m.HP -= damage
	m.attackers[attackerID] = true
	killed := m.HP <= 0

	if killed {
		m.HP = 0
		m.dead = true
		m.respawnAt = w.now + m.stats.RespawnDelay
		m.ai = aiIdle
		m.target = ""
	} else if m.ai == aiIdle {
		// Aggro: an idle monster turns on whoever hits it.
		m.ai = aiChasing
		m.target = attackerID
	}
	w.events = append(w.events, DamageDealt{
		Source: attackerID,
		Target: targetID,
		Amount: damage,
		Killed: killed,
	})
	if killed {
		w.rewardKill(m)
	}
	return nil
}

func (w *World) respawnMonsters() {
	for _, m := range w.monsters {
		if m.dead && w.now >= m.respawnAt {
			m.dead = false
			m.HP = m.MaxHP
			m.Pos = m.spawn
		}
	}
}

func (w *World) moveX(pos Vec2, dx float64) Vec2 {
	minY, maxY := tileSpan(pos.Y)
	pos.X = w.sweep(pos.X, dx, func(col int) bool { return w.columnBlocked(col, minY, maxY) })
	return pos
}

func (w *World) moveY(pos Vec2, dy float64) Vec2 {
	minX, maxX := tileSpan(pos.X)
	pos.Y = w.sweep(pos.Y, dy, func(row int) bool { return w.rowBlocked(row, minX, maxX) })
	return pos
}

// sweep moves a hitbox centred at c by d along one axis, checking every tile
// line it would enter, and stops flush against the first blocked one.
// Checking each line (instead of only the destination) means fast movement
// can never tunnel through a wall.
func (w *World) sweep(c, d float64, blocked func(line int) bool) float64 {
	if d > 0 {
		from, to := int(math.Floor(c+half)), int(math.Floor(c+d+half))
		for line := from + 1; line <= to; line++ {
			if blocked(line) {
				return float64(line) - half - epsilon
			}
		}
	} else if d < 0 {
		from, to := int(math.Floor(c-half)), int(math.Floor(c+d-half))
		for line := from - 1; line >= to; line-- {
			if blocked(line) {
				return float64(line+1) + half + epsilon
			}
		}
	}
	return c + d
}

func (w *World) columnBlocked(x, minY, maxY int) bool {
	for y := minY; y <= maxY; y++ {
		if w.grid.IsBlocked(x, y) {
			return true
		}
	}
	return false
}

func (w *World) rowBlocked(y, minX, maxX int) bool {
	for x := minX; x <= maxX; x++ {
		if w.grid.IsBlocked(x, y) {
			return true
		}
	}
	return false
}

// tileSpan returns the range of tiles a hitbox centred at c covers on one axis.
func tileSpan(c float64) (int, int) {
	return int(math.Floor(c - half)), int(math.Floor(c + half))
}

// canOccupy checks the four corners of the player's hitbox against the grid.
func (w *World) canOccupy(pos Vec2) bool {
	minX, maxX := tileSpan(pos.X)
	minY, maxY := tileSpan(pos.Y)
	for y := minY; y <= maxY; y++ {
		for x := minX; x <= maxX; x++ {
			if w.grid.IsBlocked(x, y) {
				return false
			}
		}
	}
	return true
}

type PlayerState struct {
	ID     EntityID
	Name   string
	Color  string
	Pos    Vec2
	HP     int
	MaxHP  int
	Level  int
	XP     int
	XPNext int // total XP needed for the next level, 0 at max level
}

type MonsterState struct {
	ID    EntityID
	Kind  string
	Name  string
	Pos   Vec2
	HP    int
	MaxHP int
}

type Snapshot struct {
	Tick     uint64
	Players  []PlayerState // sorted by ID for deterministic output
	Monsters []MonsterState
}

func (w *World) Snapshot() Snapshot {
	s := Snapshot{
		Tick:     w.tick,
		Players:  make([]PlayerState, 0, len(w.players)),
		Monsters: make([]MonsterState, 0, len(w.monsters)),
	}
	for _, p := range w.players {
		s.Players = append(s.Players, playerState(p))
	}
	for _, m := range w.monsters {
		if m.dead {
			continue
		}
		s.Monsters = append(s.Monsters, monsterState(m))
	}
	sort.Slice(s.Players, func(i, j int) bool { return s.Players[i].ID < s.Players[j].ID })
	sort.Slice(s.Monsters, func(i, j int) bool { return s.Monsters[i].ID < s.Monsters[j].ID })
	return s
}

// Player returns a copy of a player's state, for tests and debugging.
func (w *World) Player(id EntityID) (PlayerState, bool) {
	p, ok := w.players[id]
	if !ok {
		return PlayerState{}, false
	}
	return playerState(p), true
}

func playerState(p *Player) PlayerState {
	return PlayerState{
		ID: p.ID, Name: p.Name, Color: p.Color, Pos: p.Pos,
		HP: p.HP, MaxHP: p.MaxHP,
		Level: p.Level, XP: p.XP, XPNext: xpForNextLevel(p.Level),
	}
}

func monsterState(m *Monster) MonsterState {
	return MonsterState{ID: m.ID, Kind: m.Kind, Name: m.Name, Pos: m.Pos, HP: m.HP, MaxHP: m.MaxHP}
}
