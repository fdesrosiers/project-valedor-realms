package world

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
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
	ID      EntityID
	Name    string
	Pos     Vec2
	HP      int
	MaxHP   int
	effects []activeEffect // buffs and debuffs, see effects.go
}

type Player struct {
	Entity
	Color          string
	class          ClassStats
	Mana           float64
	MaxMana        int
	inputs         []moveInput // steps waiting to be applied, oldest first, see movement.go
	queuedSeq      uint64      // number of the last input received
	inputSeq       uint64      // number of the last input applied
	moveCredits    int         // inputs this player may use now
	nextAttackAt   float64
	abilityReadyAt map[string]float64
	Level          int
	XP             int                 // total XP earned since level 1
	bag            []string            // item IDs, see items.go
	equipment      map[ItemSlot]string // slot -> item ID
	gearAttack     int                 // attack bonus from equipment, kept by recalcStats
	party          *Party              // nil when not in a party, see party.go
	quests         map[string][]int    // active quests: quest ID -> kill count per objective, see quests.go
	questsDone     map[string]bool     // quests turned in
}

type Monster struct {
	Entity
	Kind           string               // "wolf"
	spawn          Vec2                 // where it respawns
	dead           bool                 // dead monsters are hidden and cannot be attacked
	respawnAt      float64              // world time when it comes back
	ai             aiState              // what the monster is doing
	target         EntityID             // the player it is chasing
	nextBiteAt     float64              // world time when it may bite again
	attackers      map[EntityID]bool    // players who hit it since it was last at full health
	threat         map[EntityID]float64 // aggro per player, see threat.go
	path           []Vec2               // waypoints toward the target, see monster_nav.go
	pathGoal       Tile                 // the target's tile when path was computed
	repathAt       float64              // world time of the next allowed path search
	abilityReadyAt map[string]float64   // elite abilities, see monster_abilities.go
	cast           *monsterCast         // wind-up in progress, nil most of the time, see telegraph.go
	base           MonsterStats         // as written in the content, never modified
	stats          MonsterStats         // in use right now: base + current phase, see phases.go
	phase          int                  // 0 = normal, n = base.Phases[n-1]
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
	Loot         []LootEntry      // rolled when the monster dies, see items.go
	Elite        bool             // tougher monster with special abilities
	Abilities    []MonsterAbility // see monster_abilities.go
	Boss         bool             // shown with a big health bar
	Phases       []MonsterPhase   // by decreasing BelowHP, see phases.go
}

// World is the authoritative simulation of one zone.
// It is NOT safe for concurrent use: a single goroutine (the game loop) owns it.
type World struct {
	grid       *Grid
	spawn      Vec2
	speed      float64
	players    map[EntityID]*Player
	monsters   map[EntityID]*Monster
	classes    map[string]ClassStats
	items      map[string]Item
	loot       map[EntityID]*GroundLoot
	invites    map[EntityID]invite // invitee -> pending party invite
	npcs       map[EntityID]*NPC   // quest givers, see quests.go
	quests     map[string]Quest    // quest definitions by ID
	pcg        *rand.PCG           // seeded source for loot rolls (see Seed)
	rng        *rand.Rand
	tick       uint64
	now        float64 // seconds of simulated time since the world started
	events     []any
	nextColor  int
	nextMonID  int
	nextLootID int
	regions    []Region
}

func New(grid *Grid, spawn Vec2) *World {
	pcg := rand.NewPCG(1, 2) // fixed default seed: tests are reproducible
	return &World{
		grid:     grid,
		spawn:    spawn,
		speed:    DefaultSpeed,
		players:  make(map[EntityID]*Player),
		monsters: make(map[EntityID]*Monster),
		classes:  make(map[string]ClassStats),
		items:    make(map[string]Item),
		loot:     make(map[EntityID]*GroundLoot),
		invites:  make(map[EntityID]invite),
		npcs:     make(map[EntityID]*NPC),
		quests:   make(map[string]Quest),
		pcg:      pcg,
		rng:      rand.New(pcg),
	}
}

func (w *World) Grid() *Grid { return w.grid }

// AddRegion names a part of the map.
func (w *World) AddRegion(r Region) { w.regions = append(w.regions, r) }

// Regions lists the named parts of the map, most specific first.
func (w *World) Regions() []Region { return w.regions }

// Join adds a player at the spawn point with the default class.
func (w *World) Join(id EntityID, name string) (*Player, error) {
	return w.JoinAs(id, name, "")
}

// JoinAs adds a player at the spawn point with the chosen class.
// An empty classID selects DefaultClass.
func (w *World) JoinAs(id EntityID, name, classID string) (*Player, error) {
	if _, exists := w.players[id]; exists {
		return nil, fmt.Errorf("world: player %q already joined", id)
	}
	class := DefaultClass
	if classID != "" {
		c, ok := w.classes[classID]
		if !ok {
			return nil, fmt.Errorf("%w: %q", ErrUnknownClass, classID)
		}
		class = c
	}
	p := &Player{
		Entity: Entity{
			ID:    id,
			Name:  name,
			Pos:   w.spawn,
			HP:    class.BaseHP,
			MaxHP: class.BaseHP,
		},
		Color:          palette[w.nextColor%len(palette)],
		class:          class,
		Mana:           float64(class.BaseMana),
		MaxMana:        class.BaseMana,
		abilityReadyAt: make(map[string]float64),
		equipment:      make(map[ItemSlot]string),
		quests:         make(map[string][]int),
		questsDone:     make(map[string]bool),
		Level:          1,
	}
	w.nextColor++
	w.players[id] = p
	for _, itemID := range class.StartingItems {
		if _, known := w.items[itemID]; known && len(p.bag) < BagSize {
			p.bag = append(p.bag, itemID)
		}
	}
	return p, nil
}

func (w *World) Leave(id EntityID) {
	w.leaveParty(id) // before deleting: party bookkeeping needs the player
	w.dropInvites(id)
	delete(w.players, id)
	w.forgetPlayer(id)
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
		Kind:           stats.Kind,
		spawn:          pos,
		attackers:      make(map[EntityID]bool),
		threat:         make(map[EntityID]float64),
		abilityReadyAt: make(map[string]float64),
		base:           stats,
		stats:          stats,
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

// Tick advances the simulation by dt seconds.
func (w *World) Tick(dt float64) {
	w.tick++
	w.now += dt
	w.respawnMonsters()
	w.despawnLoot()
	w.expireInvites()
	w.updateEffects()
	w.updateMonsters(dt)
	w.regenerateMana(dt)
	for _, p := range w.players {
		w.movePlayer(p, dt) // see movement.go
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
	if p.stunned() {
		return ErrStunned
	}
	if w.now < p.nextAttackAt {
		return ErrOnCooldown
	}
	if p.Pos.Dist(m.Pos) > AttackRange {
		return ErrOutOfRange
	}

	p.nextAttackAt = w.now + AttackCooldown
	w.hitMonster(p, m, attackDamage(p.Level)+p.attackBonus())
	return nil
}

// hitMonster applies player damage to a monster, triggers aggro, records
// DamageDealt, and rewards kill XP when the monster dies.
func (w *World) hitMonster(p *Player, m *Monster, damage int) {
	damage = m.mitigate(damage)
	m.HP -= damage
	m.attackers[p.ID] = true
	killed := m.HP <= 0

	if killed {
		m.HP = 0
		m.dead = true
		m.respawnAt = w.now + m.stats.RespawnDelay
		m.ai = aiIdle
		m.target = ""
		m.cast = nil
		m.effects = nil // death removes every buff and debuff
		clear(m.threat)
	} else {
		// Aggro: damage is threat; the monster chases whoever tops its table.
		w.addThreat(m, p.ID, float64(damage))
		w.updatePhase(m) // see phases.go
	}
	w.events = append(w.events, DamageDealt{
		Source: p.ID,
		Target: m.ID,
		Amount: damage,
		Killed: killed,
	})
	if killed {
		w.rewardKill(m)
		w.dropLoot(m)
	}
}

func (w *World) respawnMonsters() {
	for _, m := range w.monsters {
		if m.dead && w.now >= m.respawnAt {
			m.dead = false
			m.HP = m.MaxHP
			m.Pos = m.spawn
			clear(m.abilityReadyAt)
			m.resetPhase()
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
	ID        EntityID
	Name      string
	Color     string
	Class     string
	Pos       Vec2
	HP        int
	MaxHP     int
	Mana      int
	MaxMana   int
	Level     int
	XP        int
	XPNext    int                // total XP needed for the next level, 0 at max level
	Cooldowns map[string]float64 // remaining seconds for active cooldowns
	Effects   []EffectState      // active buffs and debuffs, sorted by ID
	InputSeq  uint64             // last input included in Pos
	Speed     float64            // tiles/s right now, slows and stuns included
}

type MonsterState struct {
	ID      EntityID
	Kind    string
	Name    string
	Pos     Vec2
	HP      int
	MaxHP   int
	Target  EntityID // player being chased, empty when idle or returning
	Effects []EffectState
	Elite   bool
	Cast    *CastState // telegraphed attack being wound up, nil if none
	Boss    bool
	Phase   string // name of the current phase, empty for the normal one
}

type Snapshot struct {
	Tick     uint64
	Players  []PlayerState // sorted by ID for deterministic output
	Monsters []MonsterState
	Loot     []LootState
}

func (w *World) Snapshot() Snapshot {
	s := Snapshot{
		Tick:     w.tick,
		Players:  make([]PlayerState, 0, len(w.players)),
		Monsters: make([]MonsterState, 0, len(w.monsters)),
	}
	for _, p := range w.players {
		s.Players = append(s.Players, w.playerState(p))
	}
	for _, m := range w.monsters {
		if m.dead {
			continue
		}
		s.Monsters = append(s.Monsters, monsterState(m, w.now))
	}
	sort.Slice(s.Players, func(i, j int) bool { return s.Players[i].ID < s.Players[j].ID })
	sort.Slice(s.Monsters, func(i, j int) bool { return s.Monsters[i].ID < s.Monsters[j].ID })
	s.Loot = w.lootStates()
	return s
}

// Player returns a copy of a player's state, for tests and debugging.
func (w *World) Player(id EntityID) (PlayerState, bool) {
	p, ok := w.players[id]
	if !ok {
		return PlayerState{}, false
	}
	return w.playerState(p), true
}

func (w *World) playerState(p *Player) PlayerState {
	var cds map[string]float64
	if rem := p.nextAttackAt - w.now; rem > 0 {
		cds = map[string]float64{"attack": rem}
	}
	for id, readyAt := range p.abilityReadyAt {
		if rem := readyAt - w.now; rem > 0 {
			if cds == nil {
				cds = make(map[string]float64)
			}
			cds[id] = rem
		}
	}
	return PlayerState{
		ID: p.ID, Name: p.Name, Color: p.Color, Class: p.class.ID, Pos: p.Pos,
		HP: p.HP, MaxHP: p.MaxHP,
		Mana: int(p.Mana), MaxMana: p.MaxMana,
		Level: p.Level, XP: p.XP, XPNext: xpForNextLevel(p.Level),
		Cooldowns: cds,
		Effects:   p.effectStates(w.now),
		InputSeq:  p.inputSeq,
		Speed:     w.speed * p.speedFactor(),
	}
}

func monsterState(m *Monster, now float64) MonsterState {
	return MonsterState{
		ID: m.ID, Kind: m.Kind, Name: m.Name, Pos: m.Pos, HP: m.HP, MaxHP: m.MaxHP,
		Target: m.target, Effects: m.effectStates(now), Elite: m.stats.Elite,
		Cast: m.castState(now),
		Boss: m.stats.Boss, Phase: m.phaseName(),
	}
}
