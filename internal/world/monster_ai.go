package world

// Monster AI: a tiny state machine, updated every tick.
//
//	idle --(hit by a player)--> chasing --(target dead/gone or leash)--> returning
//	  ^                                                                    |
//	  +--------------------(back at spawn, full health)--------------------+

// Default monster tuning, used by SpawnMonster (tests). Real monsters get
// their values from content files through Spawn.
const (
	MonsterSpeed = 4.0 // tiles/s: slower than players, so they can flee
	BiteRange    = 1.2 // tiles, centre to centre
	BiteCooldown = 2.0 // seconds between two bites
	BiteDamage   = 8   // HP removed per bite
	LeashRadius  = 8.0 // tiles from spawn before the monster gives up
)

type aiState int

const (
	aiIdle aiState = iota
	aiChasing
	aiReturning
)

func (w *World) updateMonsters(dt float64) {
	// In ID order: attacks create events and can kill, so the outcome must not
	// depend on Go's random map iteration.
	for _, m := range w.sortedMonsters() {
		if m.dead {
			continue
		}
		switch m.ai {
		case aiChasing:
			w.chase(m, dt)
		case aiReturning:
			w.returnHome(m, dt)
		}
	}
}

func (w *World) chase(m *Monster, dt float64) {
	w.pickTarget(m)
	p, ok := w.players[m.target]
	if !ok || m.Pos.Dist(m.spawn) > m.stats.LeashRadius {
		w.evade(m)
		return
	}
	if m.stunned() {
		m.cast = nil // a stun interrupts a wind-up
		return       // no moving, no biting
	}
	if m.cast != nil {
		w.updateCast(m) // rooted until the hit lands, see telegraph.go
		return
	}
	if w.useMonsterAbility(m, p) {
		return // the ability took this tick
	}

	if m.Pos.Dist(p.Pos) > m.stats.BiteRange {
		// Move toward the target around walls (monster_nav.go). If no path
		// exists, the player is unreachable: give up and go home.
		if !w.navigateToward(m, p.Pos, dt) {
			w.evade(m)
		}
		return
	}

	if w.now >= m.nextBiteAt {
		m.nextBiteAt = w.now + m.stats.BiteCooldown
		w.damagePlayer(m.ID, p, m.stats.BiteDamage)
	}
}

// returnHome walks straight back to spawn, ignoring walls (like an evading
// mob in WoW), and heals to full on arrival.
func (w *World) returnHome(m *Monster, dt float64) {
	dist := m.Pos.Dist(m.spawn)
	step := m.stats.Speed * dt
	if dist <= step {
		m.Pos = m.spawn
		m.HP = m.MaxHP
		m.ai = aiIdle
		clear(m.attackers) // full health again: old hits no longer count
		clear(m.threat)
		m.resetPhase()
		return
	}
	dir := m.spawn.Sub(m.Pos).Scale(1 / dist)
	m.Pos = m.Pos.Add(dir.Scale(step))
}

// damagePlayer applies damage to a player (after shields) and reports whether
// it killed them. A killed player respawns at the world spawn with full
// health and mana, no effects, and monsters chasing them move on.
func (w *World) damagePlayer(source EntityID, p *Player, amount int) bool {
	amount = p.mitigate(amount)
	p.HP -= amount
	killed := p.HP <= 0
	if killed {
		p.effects = nil
		p.HP = p.MaxHP
		p.Mana = float64(p.MaxMana)
		p.Pos = w.spawn
		w.forgetPlayer(p.ID) // monsters move on to the next player on their table
	}
	w.events = append(w.events, DamageDealt{
		Source: source,
		Target: p.ID,
		Amount: amount,
		Killed: killed,
	})
	return killed
}
