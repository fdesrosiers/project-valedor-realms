package world

// Telegraphed attacks: the monster SHOWS where it will hit, then hits.
//
// Every other attack in the game happens in one instant: check the range,
// apply the damage. A telegraph is spread over time, so the monster has to
// remember what it is doing between two ticks. That is a state machine:
//
//	(no cast) --startSlam--> wind-up --CastTime elapsed--> impact --> (no cast)
//	                            |
//	                            +--stunned, killed or evading--> cancelled
//
// Design choices worth knowing:
//   - The zone is LOCKED on the ground when the wind-up starts. It does not
//     follow the target, otherwise dodging would be impossible.
//   - Who gets hit is decided at IMPACT, not at the start: whoever stands in
//     the zone at that moment, target or not. Moving out is the counterplay.
//   - The monster is rooted during the wind-up: no walking, no biting. That is
//     the price it pays, and the party's window to deal damage.
//   - We store the world time of the impact (resolvesAt) instead of a countdown
//     decreased every tick. Like cooldowns, a deadline cannot drift, and tests
//     can cover the whole wind-up with a few Tick calls.
//   - The cast is part of the monster's STATE, sent in every snapshot, rather
//     than a "started" event. A player who joins halfway sees the zone, and a
//     cancelled cast simply vanishes: there is no "cancelled" event to forget.

// monsterCast is a wind-up in progress.
type monsterCast struct {
	ability    MonsterAbility
	center     Vec2    // locked when the wind-up starts
	resolvesAt float64 // world time of the impact
}

// CastState is the public, read-only view of a wind-up (snapshots).
type CastState struct {
	Ability   string
	Name      string
	Center    Vec2
	Radius    float64
	Remaining float64 // seconds before the impact
	Duration  float64 // full wind-up, so clients can draw the progress
}

// startSlam begins a wind-up on a player's current position: the chased one, or
// a random one if the ability says so.
func (w *World) startSlam(m *Monster, target *Player, ab MonsterAbility) bool {
	if ab.Target == TargetRandom {
		target = w.randomSlamTarget(m, target, ab)
	}
	if !w.canSlam(m, target, ab) {
		return false
	}
	m.cast = &monsterCast{ability: ab, center: target.Pos, resolvesAt: w.now + ab.CastTime}
	return true
}

// randomSlamTarget picks someone in the fight OTHER than the chased player, who
// already has the bites to deal with. If nobody else can be aimed at (a solo
// fight, or everyone out of reach), it falls back on the chased player.
//
// Going through sortedPlayers matters: with the same seed, the same index must
// always give the same player, so the list cannot follow Go's map order.
func (w *World) randomSlamTarget(m *Monster, chased *Player, ab MonsterAbility) *Player {
	var others []*Player
	for _, p := range w.sortedPlayers() {
		_, inFight := m.threat[p.ID]
		if inFight && p != chased && w.canSlam(m, p, ab) {
			others = append(others, p)
		}
	}
	if len(others) == 0 {
		return chased
	}
	return others[w.rng.IntN(len(others))]
}

// canSlam reports whether a slam may be aimed at a player.
func (w *World) canSlam(m *Monster, target *Player, ab MonsterAbility) bool {
	if m.Pos.Dist(target.Pos) > ab.Range || !w.clearLine(m.Pos, target.Pos) {
		return false
	}
	// Fairness: never telegraph at someone who cannot move. Without this, the
	// Alpha's charge (1s stun) followed by a slam would eat most of the
	// player's time to react.
	return !target.stunned()
}

// updateCast waits for the end of the wind-up, then lands the hit.
func (w *World) updateCast(m *Monster) {
	if w.now < m.cast.resolvesAt-epsilon {
		return // still winding up
	}
	ab, center := m.cast.ability, m.cast.center
	m.cast = nil                                  // before the hits: one of them may send the monster home
	m.nextBiteAt = w.now + m.stats.BiteCooldown/2 // recovery: a breath before biting

	w.events = append(w.events, MonsterAbilityUsed{
		Monster: m.ID, Ability: ab.ID, Name: ab.Name, Kind: ab.Kind,
		From: m.Pos, Pos: center, Range: ab.Radius,
	})
	// List the victims first, hit them after: a killed player is moved to the
	// spawn point, which must not change who else is in the zone.
	for _, p := range w.playersInRange(center, ab.Radius) {
		killed := w.damagePlayer(m.ID, p, ab.Power)
		if !killed && ab.Effect != nil {
			w.applyEffect(&p.Entity, ab.ID, *ab.Effect, m.ID)
		}
	}
}

// playersInRange returns the players whose centre is within radius, in ID order.
func (w *World) playersInRange(center Vec2, radius float64) []*Player {
	var hits []*Player
	for _, p := range w.sortedPlayers() {
		if center.Dist(p.Pos) <= radius {
			hits = append(hits, p)
		}
	}
	return hits
}

func (m *Monster) castState(now float64) *CastState {
	if m.cast == nil {
		return nil
	}
	ab := m.cast.ability
	return &CastState{
		Ability: ab.ID, Name: ab.Name, Center: m.cast.center, Radius: ab.Radius,
		Remaining: max(0, m.cast.resolvesAt-now), Duration: ab.CastTime,
	}
}
