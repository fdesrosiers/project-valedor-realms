package world

// Status effects: temporary buffs and debuffs on players and monsters.
//
// An effect is "data with a timer": it is stored on the Entity (shared by
// players and monsters), it changes how other systems behave while it lasts,
// and updateEffects removes it when its time is up.
//
//   - slow:   movement speed is multiplied by (1 - Magnitude)
//   - dot:    "damage over time", Magnitude damage every DoTInterval seconds
//   - shield: incoming damage is reduced by Magnitude (0.5 = half damage)
//   - stun:   cannot move, attack or cast
//   - taunt:  (monsters) must attack whoever applied it, see pickTarget
//
// Design choices worth knowing:
//   - Effects are keyed by ID (usually the ability that applied them).
//     Re-applying the same ID refreshes it instead of stacking, so spamming
//     Frost Nova cannot slow a monster to 0. Different IDs do coexist.
//   - When several effects of the same kind coexist, the STRONGEST wins
//     (max), they are not added up. Simple and impossible to abuse.
//   - Other systems never look at the effect list directly: they ask
//     questions (speedFactor, stunned, mitigate). Adding a new effect kind
//     then only touches this file and the place that uses its answer.

import (
	"errors"
	"math"
	"sort"
)

type EffectKind string

const (
	EffectSlow   EffectKind = "slow"
	EffectDoT    EffectKind = "dot"
	EffectShield EffectKind = "shield"
	EffectStun   EffectKind = "stun"
	EffectTaunt  EffectKind = "taunt"
)

// DoTInterval is the time between two damage-over-time ticks, in seconds.
const DoTInterval = 1.0

// ErrStunned is returned when a stunned player tries to attack or cast.
var ErrStunned = errors.New("world: stunned")

// EffectSpec describes an effect, as written in content files.
type EffectSpec struct {
	Kind      EffectKind
	Duration  float64 // seconds
	Magnitude float64 // meaning depends on Kind, see the top of this file
}

// activeEffect is an EffectSpec currently running on an entity.
type activeEffect struct {
	EffectSpec
	id         string
	source     EntityID // who applied it: gets threat and XP for DoT damage
	expiresAt  float64
	nextTickAt float64 // DoT only
}

// EffectState is the public, read-only view of an active effect (snapshots).
type EffectState struct {
	ID        string
	Kind      EffectKind
	Remaining float64
}

// EffectApplied is recorded when an effect lands, so clients can show it.
type EffectApplied struct {
	Target   EntityID
	Source   EntityID
	ID       string
	Kind     EffectKind
	Duration float64
}

// applyEffect puts an effect on an entity, or refreshes it if the same ID is
// already there.
func (w *World) applyEffect(target *Entity, id string, spec EffectSpec, source EntityID) {
	fx := activeEffect{
		EffectSpec: spec,
		id:         id,
		source:     source,
		expiresAt:  w.now + spec.Duration,
		nextTickAt: w.now + DoTInterval,
	}
	replaced := false
	for i := range target.effects {
		if target.effects[i].id == id {
			target.effects[i] = fx
			replaced = true
			break
		}
	}
	if !replaced {
		target.effects = append(target.effects, fx)
	}
	w.events = append(w.events, EffectApplied{
		Target: target.ID, Source: source, ID: id, Kind: spec.Kind, Duration: spec.Duration,
	})
}

// strongest returns the biggest Magnitude among effects of one kind (0 if none).
func (e *Entity) strongest(kind EffectKind) float64 {
	best := 0.0
	for _, fx := range e.effects {
		if fx.Kind == kind {
			best = math.Max(best, fx.Magnitude)
		}
	}
	return best
}

// stunned reports whether the entity is stunned.
func (e *Entity) stunned() bool {
	for _, fx := range e.effects {
		if fx.Kind == EffectStun {
			return true
		}
	}
	return false
}

// forcedTarget returns who this entity is forced to attack ("" if nobody).
// It is named after the concept, not after the Taunt ability: anything that
// must force a target (a boss fixating on someone...) can apply this effect.
//
// There is no timer here: the deadline is the effect's expiresAt, and
// updateEffects removes the effect once w.now reaches it. As long as the
// effect is in the list, the taunt holds. If several taunts coexist, the one
// that ends last wins.
func (e *Entity) forcedTarget() EntityID {
	var by EntityID
	latest := 0.0
	for _, fx := range e.effects {
		if fx.Kind == EffectTaunt && fx.expiresAt > latest {
			by, latest = fx.source, fx.expiresAt
		}
	}
	return by
}

// speedFactor is the multiplier to apply to movement speed: 1 normally,
// lower when slowed, 0 when stunned.
func (e *Entity) speedFactor() float64 {
	if e.stunned() {
		return 0
	}
	return math.Max(0, 1-e.strongest(EffectSlow))
}

// mitigate returns the damage left after shields. A hit always does at
// least 1 damage, so shields can never make someone invulnerable.
func (e *Entity) mitigate(amount int) int {
	reduced := int(math.Round(float64(amount) * (1 - e.strongest(EffectShield))))
	return max(reduced, min(amount, 1))
}

// effectStates lists active effects, sorted by ID, for snapshots.
func (e *Entity) effectStates(now float64) []EffectState {
	if len(e.effects) == 0 {
		return nil
	}
	out := make([]EffectState, 0, len(e.effects))
	for _, fx := range e.effects {
		out = append(out, EffectState{ID: fx.id, Kind: fx.Kind, Remaining: fx.expiresAt - now})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// dotTick is one batch of damage-over-time damage to apply.
type dotTick struct {
	source EntityID
	amount int
}

// advanceEffects removes expired effects and returns the DoT damage that
// became due. It does NOT apply the damage: applying it could kill the entity
// and clear its effect list while we are still looping over it. Collect
// first, apply after: a classic way to avoid modifying what you iterate.
func (e *Entity) advanceEffects(now float64) []dotTick {
	var due []dotTick
	kept := e.effects[:0] // filter in place, reusing the same backing array
	for _, fx := range e.effects {
		if fx.Kind == EffectDoT {
			// A loop, not an if: one long Tick (as in tests) may cover
			// several intervals. Ticks after expiry do not count.
			n := 0
			for fx.nextTickAt <= now+epsilon && fx.nextTickAt <= fx.expiresAt+epsilon {
				n++
				fx.nextTickAt += DoTInterval
			}
			if n > 0 {
				due = append(due, dotTick{source: fx.source, amount: n * int(fx.Magnitude)})
			}
		}
		if now < fx.expiresAt-epsilon {
			kept = append(kept, fx)
		}
	}
	e.effects = kept
	if len(e.effects) == 0 {
		e.effects = nil
	}
	return due
}

// updateEffects runs once per tick. Entities are visited in ID order because
// DoT damage creates events and can kill: the order must not depend on Go's
// random map iteration.
func (w *World) updateEffects() {
	for _, m := range w.sortedMonsters() {
		if m.dead {
			continue
		}
		for _, d := range m.advanceEffects(w.now) {
			if m.dead {
				break // killed by an earlier tick of this batch
			}
			if p, ok := w.players[d.source]; ok {
				w.hitMonster(p, m, d.amount) // threat and XP go to the caster
			}
			// If the caster left the game, the remaining burn just fizzles.
		}
	}
	for _, p := range w.sortedPlayers() {
		for _, d := range p.advanceEffects(w.now) {
			if w.damagePlayer(d.source, p, d.amount) {
				break // died and respawned clean: drop the rest of the batch
			}
		}
	}
}

func (w *World) sortedMonsters() []*Monster {
	out := make([]*Monster, 0, len(w.monsters))
	for _, m := range w.monsters {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (w *World) sortedPlayers() []*Player {
	out := make([]*Player, 0, len(w.players))
	for _, p := range w.players {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
