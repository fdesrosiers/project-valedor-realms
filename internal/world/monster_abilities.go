package world

// Monster abilities: what makes an elite more than a big wolf.
//
// Each tick, a chasing monster first checks its abilities in content order
// and uses the FIRST one that is ready and whose conditions are met. Using an
// ability takes the whole tick (no move, no bite). Order in the data file is
// therefore the priority: put the ability you want first, first.
//
//   - howl:   calls every idle monster within Range to attack the howler's
//     target. Ready at the start of a fight, so packs pull together.
//   - charge: if the target is between MinRange and Range away and in line
//     of sight, the monster dashes next to it, hits for Power and applies
//     Effect (typically a short stun). Punishes kiting and ranged pulls.
//   - slam:   shows a danger zone of Radius under the target, then hits
//     everyone still inside after CastTime seconds. See telegraph.go.
//
// Cooldowns reset when the monster evades or respawns: each fresh pull
// starts with every ability ready, like a WoW boss reset.

const (
	MonsterHowl   = "howl"
	MonsterCharge = "charge"
	MonsterSlam   = "slam"
)

// TargetRandom makes an ability aim at a random player in the fight instead of
// the one being chased.
const TargetRandom = "random"

// chargeStopDistance is how far from the target a charge ends (centre to
// centre): close enough to bite right after, far enough not to overlap.
const chargeStopDistance = 0.9

// MonsterAbility describes one monster skill. It comes from data files.
type MonsterAbility struct {
	ID       string
	Name     string
	Kind     string // MonsterHowl, MonsterCharge or MonsterSlam
	Cooldown float64
	Range    float64
	MinRange float64 // charge only
	CastTime float64 // slam only: wind-up in seconds
	Radius   float64 // slam only: size of the danger zone
	Power    int     // charge and slam: damage on impact
	Target   string  // slam only: "" = the chased player, or TargetRandom
	Effect   *EffectSpec
}

// MonsterAbilityUsed is recorded when a monster uses an ability (for visuals).
type MonsterAbilityUsed struct {
	Monster EntityID
	Ability string
	Name    string
	Kind    string
	Target  EntityID
	From    Vec2    // where the monster was (charge start)
	Pos     Vec2    // where the monster is now (slam: centre of the zone)
	Range   float64 // slam: radius of the zone
}

// useMonsterAbility tries the monster's abilities in order and reports
// whether one was used this tick.
func (w *World) useMonsterAbility(m *Monster, target *Player) bool {
	for _, ab := range m.stats.Abilities {
		if w.now < m.abilityReadyAt[ab.ID] {
			continue
		}
		var used bool
		switch ab.Kind {
		case MonsterHowl:
			used = w.howl(m, target, ab)
		case MonsterCharge:
			used = w.charge(m, target, ab)
		case MonsterSlam:
			used = w.startSlam(m, target, ab)
		}
		if used {
			m.abilityReadyAt[ab.ID] = w.now + ab.Cooldown
			return true
		}
	}
	return false
}

// howl pulls idle monsters nearby into the fight against target.
func (w *World) howl(m *Monster, target *Player, ab MonsterAbility) bool {
	w.events = append(w.events, MonsterAbilityUsed{
		Monster: m.ID, Ability: ab.ID, Name: ab.Name, Kind: ab.Kind,
		Target: target.ID, From: m.Pos, Pos: m.Pos, Range: ab.Range,
	})
	for _, other := range w.sortedMonsters() {
		if other == m || other.dead || other.ai != aiIdle || other.Pos.Dist(m.Pos) > ab.Range {
			continue
		}
		w.addThreat(other, target.ID, 1) // tiny threat: anyone hitting them takes over
	}
	return true // even with nobody around, the howl happened
}

// charge dashes at a target that is far enough away and visible.
func (w *World) charge(m *Monster, target *Player, ab MonsterAbility) bool {
	dist := m.Pos.Dist(target.Pos)
	if dist < ab.MinRange || dist > ab.Range || !w.clearLine(m.Pos, target.Pos) {
		return false
	}
	from := m.Pos
	// Land on the line between us, chargeStopDistance short of the target.
	// clearLine just checked every point of that line is walkable.
	dir := target.Pos.Sub(m.Pos).Scale(1 / dist)
	m.Pos = target.Pos.Sub(dir.Scale(chargeStopDistance))
	m.path = nil
	m.nextBiteAt = w.now + m.stats.BiteCooldown/2 // a short breath before biting

	w.events = append(w.events, MonsterAbilityUsed{
		Monster: m.ID, Ability: ab.ID, Name: ab.Name, Kind: ab.Kind,
		Target: target.ID, From: from, Pos: m.Pos, Range: ab.Range,
	})
	killed := false
	if ab.Power > 0 {
		killed = w.damagePlayer(m.ID, target, ab.Power)
	}
	if !killed && ab.Effect != nil {
		w.applyEffect(&target.Entity, ab.ID, *ab.Effect, m.ID)
	}
	return true
}
