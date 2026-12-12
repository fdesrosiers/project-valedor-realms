// Package game runs the authoritative game loop: it owns the World,
// applies player commands, ticks the simulation and broadcasts state.
// It has no networking code, so it can be tested with fake clients.
package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"time"

	"realm/internal/protocol"
	"realm/internal/world"
)

// Sender delivers an encoded message to one client without blocking.
// It returns false if the client's buffer is full (message dropped).
type Sender interface {
	Send(msg []byte) bool
}

// ErrGameStopped is returned when the game loop is no longer running.
var ErrGameStopped = errors.New("game: stopped")

type command interface{}

// joinResult is what the loop sends back to a waiting Join call.
type joinResult struct {
	id  world.EntityID
	err error
}

type joinCmd struct {
	name   string
	class  string
	sender Sender
	reply  chan joinResult
}

type leaveCmd struct{ id world.EntityID }

type inputCmd struct {
	id     world.EntityID
	dx, dy float64
}

type attackCmd struct {
	id, target world.EntityID
}

type castCmd struct {
	id      world.EntityID
	ability string
	target  world.EntityID
}

type Game struct {
	world    *world.World
	tickRate int
	cmds     chan command
	done     chan struct{}
	clients  map[world.EntityID]Sender
	nextID   int
}

func New(w *world.World, tickRate int) *Game {
	return &Game{
		world:    w,
		tickRate: tickRate,
		cmds:     make(chan command, 256),
		done:     make(chan struct{}),
		clients:  make(map[world.EntityID]Sender),
	}
}

// Run is the game loop. Everything that touches the World happens here,
// on a single goroutine: no locks needed.
func (g *Game) Run(ctx context.Context) {
	defer close(g.done)
	ticker := time.NewTicker(time.Second / time.Duration(g.tickRate))
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case c := <-g.cmds:
			g.handle(c)
		case <-ticker.C:
			g.step()
		}
	}
}

// Join registers a client and returns its player ID.
// It returns ErrGameStopped if the game loop is not running.
func (g *Game) Join(name, class string, s Sender) (world.EntityID, error) {
	reply := make(chan joinResult, 1)
	if !g.submit(joinCmd{name: name, class: class, sender: s, reply: reply}) {
		return "", ErrGameStopped
	}
	select {
	case r := <-reply:
		return r.id, r.err
	case <-g.done:
		return "", ErrGameStopped
	}
}

func (g *Game) Leave(id world.EntityID)                 { g.submit(leaveCmd{id: id}) }
func (g *Game) Input(id world.EntityID, dx, dy float64) { g.submit(inputCmd{id: id, dx: dx, dy: dy}) }

func (g *Game) Attack(id, target world.EntityID) { g.submit(attackCmd{id: id, target: target}) }

func (g *Game) Cast(id world.EntityID, ability string, target world.EntityID) {
	g.submit(castCmd{id: id, ability: ability, target: target})
}

func (g *Game) submit(c command) bool {
	select {
	case g.cmds <- c:
		return true
	case <-g.done:
		return false
	}
}

func (g *Game) handle(c command) {
	switch c := c.(type) {
	case joinCmd:
		g.handleJoin(c)
	case leaveCmd:
		g.handleLeave(c)
	case inputCmd:
		g.world.SetInput(c.id, world.Vec2{X: c.dx, Y: c.dy})
	case attackCmd:
		g.handleAttack(c)
	case castCmd:
		g.handleCast(c)
	}
}

func (g *Game) step() {
	g.world.Tick(1.0 / float64(g.tickRate))
	// Events first, then state: the client must see the damage on the
	// monster before the state that may remove it (killing blow).
	for _, e := range g.world.DrainEvents() {
		if msg, ok := encodeEvent(e); ok {
			g.broadcast(msg, "")
		}
	}
	msg := encodeState(g.world.Snapshot())
	g.broadcast(msg, "")
}

func (g *Game) welcome(id world.EntityID) []byte {
	grid := g.world.Grid()
	walls := grid.Walls()
	info := protocol.MapInfo{Width: grid.Width, Height: grid.Height, Walls: make([][2]int, len(walls))}
	for i, t := range walls {
		info.Walls[i] = [2]int{t.X, t.Y}
	}
	rawAbilities := g.world.PlayerAbilities(id)
	var abilities []protocol.AbilityInfo
	if len(rawAbilities) > 0 {
		abilities = make([]protocol.AbilityInfo, len(rawAbilities))
		for i, a := range rawAbilities {
			abilities[i] = protocol.AbilityInfo{
				ID: a.ID, Name: a.Name, Kind: string(a.Kind),
				ManaCost: a.ManaCost, Cooldown: a.Cooldown, Range: a.Range, Power: a.Power,
			}
		}
	}
	return mustJSON(protocol.Welcome{
		Type: protocol.TypeWelcome, ID: string(id), TickRate: g.tickRate, Map: info, Abilities: abilities,
	})
}

func encodeState(s world.Snapshot) []byte {
	msg := protocol.State{
		Type:     protocol.TypeState,
		Tick:     s.Tick,
		Players:  make([]protocol.PlayerState, len(s.Players)),
		Monsters: make([]protocol.MonsterState, len(s.Monsters)),
	}
	for i, p := range s.Players {
		msg.Players[i] = protocol.PlayerState{
			ID: string(p.ID), Name: p.Name, Color: p.Color, Class: p.Class,
			X: p.Pos.X, Y: p.Pos.Y, HP: p.HP, MaxHP: p.MaxHP,
			Mana: p.Mana, MaxMana: p.MaxMana,
			Level: p.Level, XP: p.XP, XPNext: p.XPNext,
			Cooldowns: p.Cooldowns,
		}
	}
	for i, m := range s.Monsters {
		msg.Monsters[i] = protocol.MonsterState{
			ID: string(m.ID), Kind: m.Kind, Name: m.Name,
			X: m.Pos.X, Y: m.Pos.Y, HP: m.HP, MaxHP: m.MaxHP,
			Target: string(m.Target),
		}
	}
	return mustJSON(msg)
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // only fails on programmer error (unsupported types)
	}
	return b
}

func (g *Game) broadcast(msg []byte, except world.EntityID) {
	for id, s := range g.clients {
		if id == except {
			continue
		}
		s.Send(msg)
	}
}

func (g *Game) handleJoin(c joinCmd) {
	g.nextID++
	id := world.EntityID(fmt.Sprintf("p%d", g.nextID))
	name := c.name
	if name == "" {
		name = fmt.Sprintf("Hero %d", g.nextID)
	}
	if _, err := g.world.JoinAs(id, name, c.class); err != nil {
		c.reply <- joinResult{err: fmt.Errorf("join %q: %w", name, err)}
		return
	}
	g.clients[id] = c.sender

	msg := mustJSON(protocol.PlayerEvent{
		Type: protocol.TypePlayerJoined,
		ID:   string(id),
		Name: name,
	})

	g.broadcast(msg, id)

	c.sender.Send(g.welcome(id))
	c.reply <- joinResult{id: id}
	log.Printf("%s joined as %q", id, name)
}

func (g *Game) handleLeave(c leaveCmd) {
	player, ok := g.world.Player(c.id)

	g.world.Leave(c.id)
	delete(g.clients, c.id)

	if ok {
		msg := mustJSON(protocol.PlayerEvent{
			Type: protocol.TypePlayerLeft,
			ID:   string(c.id),
			Name: player.Name,
		})
		g.broadcast(msg, "")
		log.Printf("%s left", c.id)
	}
}

func (g *Game) handleAttack(c attackCmd) {
	err := g.world.Attack(c.id, c.target)
	if err == nil {
		return // success: the DamageDealt event is sent at the next step
	}
	if s, ok := g.clients[c.id]; ok {
		s.Send(mustJSON(protocol.ActionFailed{
			Type:   protocol.TypeActionFailed,
			Action: protocol.TypeAttack,
			Reason: reasonFor(err),
		}))
	}
}

func (g *Game) handleCast(c castCmd) {
	err := g.world.Cast(c.id, c.ability, c.target)
	if err == nil {
		return // success: events are broadcast at the next step
	}
	if s, ok := g.clients[c.id]; ok {
		s.Send(mustJSON(protocol.ActionFailed{
			Type:   protocol.TypeActionFailed,
			Action: protocol.TypeCast,
			Reason: reasonFor(err),
		}))
	}
}

// reasonFor turns a domain error into a stable code for the client.
func reasonFor(err error) string {
	switch {
	case errors.Is(err, world.ErrOutOfRange):
		return protocol.ReasonOutOfRange
	case errors.Is(err, world.ErrOnCooldown):
		return protocol.ReasonCooldown
	case errors.Is(err, world.ErrTargetNotFound):
		return protocol.ReasonInvalidTarget
	case errors.Is(err, world.ErrNotEnoughMana):
		return protocol.ReasonNotEnoughMana
	case errors.Is(err, world.ErrUnknownAbility):
		return protocol.ReasonUnknownAbility
	case errors.Is(err, world.ErrFullHealth):
		return protocol.ReasonFullHealth
	default:
		return protocol.ReasonUnknown
	}
}

// encodeEvent converts a domain event to a network message.
// It returns false for events clients don't need to see.
func encodeEvent(e any) ([]byte, bool) {
	switch e := e.(type) {
	case world.DamageDealt:
		return mustJSON(protocol.Damage{
			Type:   protocol.TypeDamage,
			Source: string(e.Source),
			Target: string(e.Target),
			Amount: e.Amount,
			Killed: e.Killed,
		}), true
	case world.Healed:
		return mustJSON(protocol.Heal{
			Type:   protocol.TypeHeal,
			Source: string(e.Source),
			Target: string(e.Target),
			Amount: e.Amount,
		}), true
	case world.AbilityCast:
		return mustJSON(protocol.AbilityCast{
			Type:    protocol.TypeAbilityCast,
			Source:  string(e.Caster),
			Ability: e.Ability,
			Kind:    string(e.Kind),
			Target:  string(e.Target),
			X:       e.Pos.X,
			Y:       e.Pos.Y,
			Range:   e.Range,
		}), true
	case world.LeveledUp:
		return mustJSON(protocol.LevelUp{
			Type:  protocol.TypeLevelUp,
			ID:    string(e.Player),
			Level: e.Level,
		}), true
	default:
		return nil, false
	}
}
