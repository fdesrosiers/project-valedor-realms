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
	AbilityHeal   AbilityKind = "heal"   // self-heal on the caster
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
	Range    float64
	Power    int
}

// AbilityCast is recorded when a player successfully casts a class ability.
type AbilityCast struct {
	Caster  EntityID
	Ability string
	Kind    AbilityKind
	Target  EntityID // empty for AoE or self-heal
	Pos     Vec2     // target position for single-target, caster position for AoE/heal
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
func (w *World) Cast(casterID EntityID, abilityID string, targetID EntityID) error {
	p, ok := w.players[casterID]
	if !ok {
		return ErrAttackerNotFound
	}
	ab, ok := p.class.ability(abilityID)
	if !ok {
		return ErrUnknownAbility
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
			Caster:  casterID,
			Ability: ab.ID,
			Kind:    ab.Kind,
			Target:  targetID,
			Pos:     m.Pos,
			Range:   ab.Range,
		})
		w.hitMonster(p, m, abilityPower(ab.Power, p.Level))
		return nil

	case AbilityAoE:
		w.spendAbility(p, ab)
		w.events = append(w.events, AbilityCast{
			Caster:  casterID,
			Ability: ab.ID,
			Kind:    ab.Kind,
			Pos:     p.Pos,
			Range:   ab.Range,
		})
		targets := w.monstersInRange(p.Pos, ab.Range)
		dmg := abilityPower(ab.Power, p.Level)
		for _, m := range targets {
			w.hitMonster(p, m, dmg)
		}
		return nil

	case AbilityHeal:
		if p.HP >= p.MaxHP {
			return ErrFullHealth // don't waste mana and cooldown on a 0 heal
		}
		w.spendAbility(p, ab)
		amount := min(abilityPower(ab.Power, p.Level), p.MaxHP-p.HP)
		p.HP += amount
		w.events = append(w.events, AbilityCast{
			Caster:  casterID,
			Ability: ab.ID,
			Kind:    ab.Kind,
			Target:  casterID,
			Pos:     p.Pos,
		})
		w.events = append(w.events, Healed{
			Source: casterID,
			Target: casterID,
			Amount: amount,
		})
		w.addHealThreat(casterID, amount)
		return nil

	default:
		return ErrUnknownAbility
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
