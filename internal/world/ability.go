package world

import (
	"errors"
	"sort"
)

// AbilityKind determines how an ability targets and applies its effect.
type AbilityKind string

const (
	AbilityDamage AbilityKind = "damage" // single-target damage on one monster
	AbilityAoE    AbilityKind = "aoe"    // area damage around the caster
	AbilityHeal   AbilityKind = "heal"   // heal the caster, or an ally in range
	AbilityBuff   AbilityKind = "buff"   // apply the ability's effect to the caster
	AbilityTaunt  AbilityKind = "taunt"  // force one monster to attack the caster
)

var (
	ErrUnknownAbility = errors.New("world: unknown ability")
	ErrNotEnoughMana  = errors.New("world: not enough mana")
	ErrFullHealth     = errors.New("world: already at full health")
)

// Ability describes one class skill. It comes from data files, not code.
type Ability struct {
	ID       string
	Name     string
	Kind     AbilityKind
	ManaCost int
	Cooldown float64
	Range    float64 // for heals: 0 = self only, > 0 = can target allies this close
	Power    int
	Effect   *EffectSpec // optional status effect applied to whoever is hit / healed / buffed
}

// AbilityCast is recorded when a player successfully casts a class ability.
type AbilityCast struct {
	Caster  EntityID
	Ability string
	Kind    AbilityKind
	Target  EntityID // empty for AoE
	Pos     Vec2     // target position for single-target, caster position for AoE/buff
	Range   float64
}

// Healed is recorded when a player restores health.
type Healed struct {
	Source EntityID
	Target EntityID
	Amount int
}

func abilityPower(base, level int) int {
	return base + (level-1)*DamagePerLevel
}

func (c ClassStats) ability(id string) (Ability, bool) {
	for _, a := range c.Abilities {
		if a.ID == id {
			return a, true
		}
	}
	return Ability{}, false
}

// PlayerAbilities returns a copy of the player's class abilities.
func (w *World) PlayerAbilities(id EntityID) []Ability {
	p, ok := w.players[id]
	if !ok || len(p.class.Abilities) == 0 {
		return nil
	}
	out := make([]Ability, len(p.class.Abilities))
	copy(out, p.class.Abilities)
	return out
}

// Cast executes one of the player's class abilities, spending mana and
// starting its cooldown. It returns an error and changes nothing if refused.
//
// Every branch follows the same shape: validate everything first, THEN
// spend mana/cooldown and change the world. A refused cast must cost nothing.
func (w *World) Cast(casterID EntityID, abilityID string, targetID EntityID) error {
	p, ok := w.players[casterID]
	if !ok {
		return ErrAttackerNotFound
	}
	ab, ok := p.class.ability(abilityID)
	if !ok {
		return ErrUnknownAbility
	}
	if p.stunned() {
		return ErrStunned
	}
	if w.now < p.abilityReadyAt[ab.ID] {
		return ErrOnCooldown
	}
	if p.Mana < float64(ab.ManaCost) {
		return ErrNotEnoughMana
	}

	switch ab.Kind {
	case AbilityDamage:
		m, ok := w.monsters[targetID]
		if !ok || m.dead {
			return ErrTargetNotFound
		}
		if p.Pos.Dist(m.Pos) > ab.Range {
			return ErrOutOfRange
		}
		w.spendAbility(p, ab)
		w.events = append(w.events, AbilityCast{
			Caster: casterID, Ability: ab.ID, Kind: ab.Kind,
			Target: targetID, Pos: m.Pos, Range: ab.Range,
		})
		w.hitMonster(p, m, abilityPower(ab.Power, p.Level)+p.attackBonus())
		w.applyAbilityEffect(ab, p, m)
		return nil

	case AbilityTaunt:
		m, ok := w.monsters[targetID]
		// An evading monster ignores everyone until it is home: refuse, so
		// the taunt is not wasted.
		if !ok || m.dead || m.ai == aiReturning {
			return ErrTargetNotFound
		}
		if p.Pos.Dist(m.Pos) > ab.Range {
			return ErrOutOfRange
		}
		w.spendAbility(p, ab)
		w.events = append(w.events, AbilityCast{
			Caster: casterID, Ability: ab.ID, Kind: ab.Kind,
			Target: targetID, Pos: m.Pos, Range: ab.Range,
		})
		w.taunt(m, casterID)
		w.applyAbilityEffect(ab, p, m)
		return nil

	case AbilityAoE:
		w.spendAbility(p, ab)
		w.events = append(w.events, AbilityCast{
			Caster: casterID, Ability: ab.ID, Kind: ab.Kind,
			Pos: p.Pos, Range: ab.Range,
		})
		dmg := abilityPower(ab.Power, p.Level) + p.attackBonus()
		for _, m := range w.monstersInRange(p.Pos, ab.Range) {
			w.hitMonster(p, m, dmg)
			w.applyAbilityEffect(ab, p, m)
		}
		return nil

	case AbilityHeal:
		// No target (or ourselves) means self-heal. Otherwise the target must
		// be a player within range; Range 0 marks a self-only heal.
		target := p
		if targetID != "" && targetID != casterID {
			t, ok := w.players[targetID]
			if !ok {
				return ErrTargetNotFound
			}
			// Range 0 must be checked explicitly: two players standing on the
			// same spot are 0 tiles apart, which would pass "dist > Range".
			if ab.Range == 0 || p.Pos.Dist(t.Pos) > ab.Range {
				return ErrOutOfRange
			}
			target = t
		}
		if target.HP >= target.MaxHP {
			return ErrFullHealth // don't waste mana and cooldown on a 0 heal
		}
		w.spendAbility(p, ab)
		amount := min(abilityPower(ab.Power, p.Level), target.MaxHP-target.HP)
		target.HP += amount
		w.events = append(w.events, AbilityCast{
			Caster: casterID, Ability: ab.ID, Kind: ab.Kind,
			Target: target.ID, Pos: target.Pos,
		})
		w.events = append(w.events, Healed{Source: casterID, Target: target.ID, Amount: amount})
		if ab.Effect != nil {
			w.applyEffect(&target.Entity, ab.ID, *ab.Effect, casterID)
		}
		w.addHealThreat(casterID, target.ID, amount)
		return nil

	case AbilityBuff:
		w.spendAbility(p, ab)
		w.events = append(w.events, AbilityCast{
			Caster: casterID, Ability: ab.ID, Kind: ab.Kind,
			Target: casterID, Pos: p.Pos,
		})
		if ab.Effect != nil {
			w.applyEffect(&p.Entity, ab.ID, *ab.Effect, casterID)
		}
		return nil

	default:
		return ErrUnknownAbility
	}
}

// applyAbilityEffect puts an offensive ability's effect (burn, slow...) on a
// monster that survived the hit. Dead monsters keep no effects.
func (w *World) applyAbilityEffect(ab Ability, p *Player, m *Monster) {
	if ab.Effect != nil && !m.dead {
		w.applyEffect(&m.Entity, ab.ID, *ab.Effect, p.ID)
	}
}

func (w *World) spendAbility(p *Player, ab Ability) {
	p.Mana -= float64(ab.ManaCost)
	p.abilityReadyAt[ab.ID] = w.now + ab.Cooldown
}

func (w *World) monstersInRange(center Vec2, radius float64) []*Monster {
	var hits []*Monster
	for _, m := range w.monsters {
		if !m.dead && center.Dist(m.Pos) <= radius {
			hits = append(hits, m)
		}
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].ID < hits[j].ID })
	return hits
}
