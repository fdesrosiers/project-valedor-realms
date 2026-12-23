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
	"strings"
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
	key    *CharacterKey    // claimed character, nil if not saved
	saved  *world.Character // progress to restore, nil for a new character
	sender Sender
	reply  chan joinResult
}

type leaveCmd struct{ id world.EntityID }

type inputCmd struct {
	id     world.EntityID
	seq    uint64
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

// actionCmd is a generic player action that the world may refuse. Instead of
// one struct + one handler per action (party, loot, items...), the public
// method captures the world call in a closure. The closure still only RUNS on
// the game loop goroutine, so the "only the loop touches World" rule holds.
type actionCmd struct {
	id     world.EntityID
	action string // protocol message type, echoed in action_failed
	do     func(w *world.World) error
}

type Game struct {
	world    *world.World
	tickRate int
	cmds     chan command
	done     chan struct{}
	clients  map[world.EntityID]Sender
	nextID   int

	// Persistence, see persistence.go. saver is nil when it is off.
	saver      *saver
	online     map[CharacterKey]bool
	characters map[world.EntityID]CharacterKey // players whose progress is saved
	steps      int
}

func New(w *world.World, tickRate int) *Game {
	return &Game{
		world:      w,
		tickRate:   tickRate,
		cmds:       make(chan command, 256),
		done:       make(chan struct{}),
		clients:    make(map[world.EntityID]Sender),
		online:     make(map[CharacterKey]bool),
		characters: make(map[world.EntityID]CharacterKey),
	}
}

// Run is the game loop. Everything that touches the World happens here,
// on a single goroutine: no locks needed.
//
// When ctx is cancelled, everyone is saved before Done is closed.
func (g *Game) Run(ctx context.Context) {
	defer close(g.done)
	if g.saver != nil {
		stop, finished := make(chan struct{}), make(chan struct{})
		go func() {
			defer close(finished)
			g.saver.run(stop)
		}()
		defer func() {
			g.saveAll()
			close(stop)
			<-finished // the last write is on disk
		}()
	}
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

// Done is closed when the loop has stopped and every character is saved.
func (g *Game) Done() <-chan struct{} { return g.done }

// Join registers a client and returns its player ID.
// It returns ErrGameStopped if the game loop is not running.
func (g *Game) Join(name, class string, s Sender) (world.EntityID, error) {
	cmd := joinCmd{name: cleanName(name), class: class, sender: s, reply: make(chan joinResult, 1)}
	// Unnamed players are not saved: "Hero 3" is someone else after a restart.
	if g.saver != nil && cmd.name != "" {
		key := CharacterKey{Name: strings.ToLower(cmd.name), Class: class}
		saved, err := g.openCharacter(key)
		if err != nil {
			return "", err
		}
		cmd.key, cmd.saved = &key, saved
	}
	if !g.submit(cmd) {
		return "", ErrGameStopped
	}
	select {
	case r := <-cmd.reply:
		return r.id, r.err
	case <-g.done:
		return "", ErrGameStopped
	}
}

func (g *Game) Leave(id world.EntityID) { g.submit(leaveCmd{id: id}) }

// Input queues one numbered step of movement.
func (g *Game) Input(id world.EntityID, seq uint64, dx, dy float64) {
	g.submit(inputCmd{id: id, seq: seq, dx: dx, dy: dy})
}

func (g *Game) Attack(id, target world.EntityID) { g.submit(attackCmd{id: id, target: target}) }

func (g *Game) Cast(id world.EntityID, ability string, target world.EntityID) {
	g.submit(castCmd{id: id, ability: ability, target: target})
}

// PartyInvite invites another player to the caller's party.
func (g *Game) PartyInvite(id, target world.EntityID) {
	g.act(id, protocol.TypePartyInvite, func(w *world.World) error { return w.Invite(id, target) })
}

// PartyAccept accepts the caller's pending party invite.
func (g *Game) PartyAccept(id world.EntityID) {
	g.act(id, protocol.TypePartyAccept, func(w *world.World) error { return w.AcceptInvite(id) })
}

// PartyDecline refuses the caller's pending party invite.
func (g *Game) PartyDecline(id world.EntityID) {
	g.act(id, protocol.TypePartyDecline, func(w *world.World) error { return w.DeclineInvite(id) })
}

// PartyLeave makes the caller leave their party.
func (g *Game) PartyLeave(id world.EntityID) {
	g.act(id, protocol.TypePartyLeave, func(w *world.World) error { return w.LeaveParty(id) })
}

// Pickup picks up a loot bag.
func (g *Game) Pickup(id, loot world.EntityID) {
	g.act(id, protocol.TypePickup, func(w *world.World) error { return w.PickUp(id, loot) })
}

// UseItem drinks or equips the item at a bag index.
func (g *Game) UseItem(id world.EntityID, index int) {
	g.act(id, protocol.TypeUseItem, func(w *world.World) error { return w.UseItem(id, index) })
}

// Unequip moves an equipped item back to the bag.
func (g *Game) Unequip(id world.EntityID, slot string) {
	g.act(id, protocol.TypeUnequip, func(w *world.World) error { return w.Unequip(id, world.ItemSlot(slot)) })
}

// QuestAccept starts a quest offered by a nearby NPC.
func (g *Game) QuestAccept(id world.EntityID, quest string) {
	g.act(id, protocol.TypeQuestAccept, func(w *world.World) error { return w.AcceptQuest(id, quest) })
}

// QuestComplete turns in a finished quest.
func (g *Game) QuestComplete(id world.EntityID, quest string) {
	g.act(id, protocol.TypeQuestComplete, func(w *world.World) error { return w.CompleteQuest(id, quest) })
}

// QuestAbandon drops an active quest.
func (g *Game) QuestAbandon(id world.EntityID, quest string) {
	g.act(id, protocol.TypeQuestAbandon, func(w *world.World) error { return w.AbandonQuest(id, quest) })
}

func (g *Game) act(id world.EntityID, action string, do func(w *world.World) error) {
	g.submit(actionCmd{id: id, action: action, do: do})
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
	case claimCmd:
		g.handleClaim(c)
	case releaseCmd:
		delete(g.online, c.key)
	case leaveCmd:
		g.handleLeave(c)
	case inputCmd:
		g.world.QueueInput(c.id, c.seq, world.Vec2{X: c.dx, Y: c.dy})
	case attackCmd:
		g.handleAttack(c)
	case castCmd:
		g.handleCast(c)
	case actionCmd:
		if err := c.do(g.world); err != nil {
			g.sendFailure(c.id, c.action, err)
		}
	}
}

func (g *Game) step() {
	g.world.Tick(1.0 / float64(g.tickRate))
	// Events first, then state: the client must see the damage on the
	// monster before the state that may remove it (killing blow).
	sent := make(onceSet)
	for _, e := range g.world.DrainEvents() {
		g.deliver(e, sent)
	}
	msg := encodeState(g.world.Snapshot())
	g.broadcast(msg, "")

	g.steps++
	if g.steps%(g.tickRate*AutosaveInterval) == 0 {
		g.saveAll()
	}
}

// onceSet remembers which "full refresh" messages (inventory, quest log) were
// already sent to which player during this tick. Those messages carry the
// complete, final state, so several changes in one tick (loot + equip, or a
// kill that bumps two quests...) need only one message.
type onceSet map[onceKey]bool

type onceKey struct {
	player world.EntityID
	msg    string
}

// first reports whether this is the first (player, msg) of the tick.
func (s onceSet) first(player world.EntityID, msg string) bool {
	k := onceKey{player: player, msg: msg}
	if s[k] {
		return false
	}
	s[k] = true
	return true
}

// deliver routes one domain event: most are broadcast, but party, inventory
// and quest events concern a single player and go only to them.
func (g *Game) deliver(e any, sent onceSet) {
	switch e := e.(type) {
	case world.PartyInvited:
		g.sendTo(e.To, protocol.PartyInviteReceived{Type: protocol.TypePartyInvite, From: string(e.From), Name: e.FromName})
	case world.PartyDeclined:
		g.sendTo(e.From, protocol.PartyDeclined{Type: protocol.TypePartyDeclined, ID: string(e.By), Name: e.ByName})
	case world.PartyUpdate:
		members := make([]string, len(e.Members))
		for i, m := range e.Members {
			members[i] = string(m)
		}
		g.sendTo(e.Player, protocol.Party{Type: protocol.TypeParty, Leader: string(e.Leader), Members: members})
	case world.ItemLooted:
		g.sendTo(e.Player, protocol.ItemLooted{Type: protocol.TypeItemLooted, Item: e.Item, Name: e.Name})
	case world.InventoryChanged:
		if sent.first(e.Player, protocol.TypeInventory) {
			if inv, ok := g.inventory(e.Player); ok {
				g.sendTo(e.Player, inv)
			}
		}
	case world.QuestsChanged:
		// Built when the event is delivered, so it is already the state at
		// the END of the tick: later changes in this tick are included.
		if sent.first(e.Player, protocol.TypeQuests) {
			if log, ok := g.questLog(e.Player); ok {
				g.sendTo(e.Player, log)
			}
		}
	case world.QuestCompleted:
		g.sendTo(e.Player, protocol.QuestCompleted{Type: protocol.TypeQuestCompleted, Quest: e.Quest, Name: e.Name, XP: e.XP})
	default:
		if msg, ok := encodeEvent(e); ok {
			g.broadcast(msg, "")
		}
	}
}

// sendTo encodes v and sends it to one connected player, if still there.
func (g *Game) sendTo(id world.EntityID, v any) {
	if s, ok := g.clients[id]; ok {
		s.Send(mustJSON(v))
	}
}

func (g *Game) inventory(id world.EntityID) (protocol.Inventory, bool) {
	bag, equipped, ok := g.world.Inventory(id)
	if !ok {
		return protocol.Inventory{}, false
	}
	inv := protocol.Inventory{
		Type:      protocol.TypeInventory,
		Bag:       make([]protocol.ItemInfo, len(bag)),
		Equipment: make(map[string]protocol.ItemInfo, len(equipped)),
		BagSize:   world.BagSize,
	}
	for i, it := range bag {
		inv.Bag[i] = itemInfo(it)
	}
	for slot, it := range equipped {
		inv.Equipment[string(slot)] = itemInfo(it)
	}
	return inv, true
}

func (g *Game) questLog(id world.EntityID) (protocol.Quests, bool) {
	log, ok := g.world.QuestLog(id)
	if !ok {
		return protocol.Quests{}, false
	}
	msg := protocol.Quests{Type: protocol.TypeQuests, Quests: make([]protocol.QuestInfo, len(log))}
	for i, q := range log {
		info := protocol.QuestInfo{
			ID: q.ID, Name: q.Name, Description: q.Description, Giver: string(q.Giver),
			Status: string(q.Status), RewardXP: q.RewardXP,
			Objectives: make([]protocol.ObjectiveInfo, len(q.Objectives)),
		}
		for j, o := range q.Objectives {
			info.Objectives[j] = protocol.ObjectiveInfo{
				Kind: string(o.Kind), Target: o.Target, Name: o.Name, Count: o.Count, Progress: o.Progress,
			}
		}
		for _, it := range q.RewardItems {
			info.RewardItems = append(info.RewardItems, itemInfo(it))
		}
		msg.Quests[i] = info
	}
	return msg, true
}

func itemInfo(it world.Item) protocol.ItemInfo {
	return protocol.ItemInfo{
		ID: it.ID, Name: it.Name, Slot: string(it.Slot), Attack: it.Attack,
		BonusHP: it.BonusHP, BonusMana: it.BonusMana, Heal: it.Heal, RestoreMana: it.RestoreMana,
	}
}

func effectInfo(e *world.EffectSpec) *protocol.EffectInfo {
	if e == nil {
		return nil
	}
	return &protocol.EffectInfo{Kind: string(e.Kind), Duration: e.Duration, Magnitude: e.Magnitude}
}

func activeEffects(fx []world.EffectState) []protocol.ActiveEffect {
	if len(fx) == 0 {
		return nil
	}
	out := make([]protocol.ActiveEffect, len(fx))
	for i, e := range fx {
		out[i] = protocol.ActiveEffect{ID: e.ID, Kind: string(e.Kind), Remaining: e.Remaining}
	}
	return out
}

func castInfo(c *world.CastState) *protocol.CastInfo {
	if c == nil {
		return nil
	}
	return &protocol.CastInfo{
		Ability: c.Ability, Name: c.Name, X: c.Center.X, Y: c.Center.Y,
		Radius: c.Radius, Remaining: c.Remaining, Duration: c.Duration,
	}
}

func mapInfo(w *world.World) protocol.MapInfo {
	grid := w.Grid()
	info := protocol.MapInfo{
		Width: grid.Width, Height: grid.Height, Tiles: grid.Rows,
		Legend: make(map[string]protocol.TileInfo, len(grid.Legend)),
	}
	for char, kind := range grid.Legend {
		info.Legend[string(rune(char))] = protocol.TileInfo{Name: kind.Name, Blocked: kind.Blocked}
	}
	for _, r := range w.Regions() {
		info.Regions = append(info.Regions, protocol.RegionInfo{
			ID: r.ID, Name: r.Name, Subtitle: r.Subtitle,
			X: r.Pos.X, Y: r.Pos.Y, Width: r.Size.X, Height: r.Size.Y,
		})
	}
	return info
}

func (g *Game) welcome(id world.EntityID) []byte {
	info := mapInfo(g.world)
	rawAbilities := g.world.PlayerAbilities(id)
	var abilities []protocol.AbilityInfo
	if len(rawAbilities) > 0 {
		abilities = make([]protocol.AbilityInfo, len(rawAbilities))
		for i, a := range rawAbilities {
			abilities[i] = protocol.AbilityInfo{
				ID: a.ID, Name: a.Name, Kind: string(a.Kind),
				ManaCost: a.ManaCost, Cooldown: a.Cooldown, Range: a.Range, Power: a.Power,
				Effect: effectInfo(a.Effect),
			}
		}
	}
	var npcs []protocol.NPCInfo
	for _, n := range g.world.NPCs() {
		npcs = append(npcs, protocol.NPCInfo{ID: string(n.ID), Name: n.Name, X: n.Pos.X, Y: n.Pos.Y})
	}
	return mustJSON(protocol.Welcome{
		Type: protocol.TypeWelcome, ID: string(id), TickRate: g.tickRate, Map: info, Abilities: abilities,
		NPCs: npcs,
	})
}

func encodeState(s world.Snapshot) []byte {
	msg := protocol.State{
		Type:     protocol.TypeState,
		Tick:     s.Tick,
		Players:  make([]protocol.PlayerState, len(s.Players)),
		Monsters: make([]protocol.MonsterState, len(s.Monsters)),
		Loot:     make([]protocol.LootState, len(s.Loot)),
	}
	for i, l := range s.Loot {
		msg.Loot[i] = protocol.LootState{ID: string(l.ID), Item: l.Item, Name: l.Name, X: l.Pos.X, Y: l.Pos.Y}
	}
	for i, p := range s.Players {
		msg.Players[i] = protocol.PlayerState{
			ID: string(p.ID), Name: p.Name, Color: p.Color, Class: p.Class,
			X: p.Pos.X, Y: p.Pos.Y, HP: p.HP, MaxHP: p.MaxHP,
			Mana: p.Mana, MaxMana: p.MaxMana,
			Level: p.Level, XP: p.XP, XPNext: p.XPNext,
			Cooldowns: p.Cooldowns,
			Effects:   activeEffects(p.Effects),
			InputSeq:  p.InputSeq,
			Speed:     p.Speed,
		}
	}
	for i, m := range s.Monsters {
		msg.Monsters[i] = protocol.MonsterState{
			ID: string(m.ID), Kind: m.Kind, Name: m.Name,
			X: m.Pos.X, Y: m.Pos.Y, HP: m.HP, MaxHP: m.MaxHP,
			Target:  string(m.Target),
			Effects: activeEffects(m.Effects),
			Elite:   m.Elite,
			Cast:    castInfo(m.Cast),
			Boss:    m.Boss,
			Phase:   m.Phase,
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
	if err := g.addPlayer(id, name, c); err != nil {
		if c.key != nil {
			delete(g.online, *c.key)
		}
		c.reply <- joinResult{err: fmt.Errorf("join %q: %w", name, err)}
		return
	}
	g.clients[id] = c.sender
	if c.key != nil {
		g.characters[id] = *c.key
	}

	msg := mustJSON(protocol.PlayerEvent{
		Type: protocol.TypePlayerJoined,
		ID:   string(id),
		Name: name,
	})

	g.broadcast(msg, id)

	c.sender.Send(g.welcome(id))
	if inv, ok := g.inventory(id); ok {
		c.sender.Send(mustJSON(inv)) // starting items
	}
	if log, ok := g.questLog(id); ok {
		c.sender.Send(mustJSON(log)) // quests available at level 1
	}
	c.reply <- joinResult{id: id}
	log.Printf("%s joined as %q", id, name)
}

// addPlayer puts a new or returning player in the world.
func (g *Game) addPlayer(id world.EntityID, name string, c joinCmd) error {
	if c.saved == nil {
		_, err := g.world.JoinAs(id, name, c.class)
		return err
	}
	dropped, err := g.world.Restore(id, name, c.class, *c.saved)
	if len(dropped) > 0 {
		log.Printf("%s: no longer in the game content, dropped from the save: %v", name, dropped)
	}
	return err
}

func (g *Game) handleLeave(c leaveCmd) {
	player, ok := g.world.Player(c.id)

	// Save before removing the player, and only then free the character: a
	// rejoin handled after this point is sure to find this save.
	g.savePlayer(c.id)
	if key, saved := g.characters[c.id]; saved {
		delete(g.characters, c.id)
		delete(g.online, key)
	}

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
	if err := g.world.Attack(c.id, c.target); err != nil {
		g.sendFailure(c.id, protocol.TypeAttack, err)
	} // success: the DamageDealt event is sent at the next step
}

func (g *Game) handleCast(c castCmd) {
	if err := g.world.Cast(c.id, c.ability, c.target); err != nil {
		g.sendFailure(c.id, protocol.TypeCast, err)
	} // success: events are broadcast at the next step
}

// sendFailure tells only the actor why their action was refused.
func (g *Game) sendFailure(id world.EntityID, action string, err error) {
	g.sendTo(id, protocol.ActionFailed{
		Type:   protocol.TypeActionFailed,
		Action: action,
		Reason: reasonFor(err),
	})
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
	case errors.Is(err, world.ErrStunned):
		return protocol.ReasonStunned
	case errors.Is(err, world.ErrAlreadyInParty):
		return protocol.ReasonAlreadyInParty
	case errors.Is(err, world.ErrPartyFull):
		return protocol.ReasonPartyFull
	case errors.Is(err, world.ErrNoInvite):
		return protocol.ReasonNoInvite
	case errors.Is(err, world.ErrNotInParty):
		return protocol.ReasonNotInParty
	case errors.Is(err, world.ErrBagFull):
		return protocol.ReasonBagFull
	case errors.Is(err, world.ErrInvalidItem):
		return protocol.ReasonInvalidItem
	case errors.Is(err, world.ErrQuestUnavailable):
		return protocol.ReasonQuestUnavailable
	case errors.Is(err, world.ErrQuestNotReady):
		return protocol.ReasonQuestNotReady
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
	case world.EffectApplied:
		return mustJSON(protocol.EffectApplied{
			Type: protocol.TypeEffectApplied, Target: string(e.Target), Source: string(e.Source),
			ID: e.ID, Kind: string(e.Kind), Duration: e.Duration,
		}), true
	case world.MonsterAbilityUsed:
		return mustJSON(protocol.MonsterAbility{
			Type: protocol.TypeMonsterAbility, Source: string(e.Monster), Ability: e.Ability,
			Name: e.Name, Kind: e.Kind, Target: string(e.Target),
			FromX: e.From.X, FromY: e.From.Y, X: e.Pos.X, Y: e.Pos.Y, Range: e.Range,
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
