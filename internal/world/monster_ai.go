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
	for _, m := range w.monsters {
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
	p, ok := w.players[m.target]
	if !ok || m.Pos.Dist(m.spawn) > m.stats.LeashRadius {
		m.ai = aiReturning
		m.target = ""
		return
	}

	dist := m.Pos.Dist(p.Pos)
	if dist > m.stats.BiteRange {
		// Move toward the target, with wall collision like players.
		dir := p.Pos.Sub(m.Pos).Scale(1 / dist)
		delta := dir.Scale(m.stats.Speed * dt)
		m.Pos = w.moveX(m.Pos, delta.X)
		m.Pos = w.moveY(m.Pos, delta.Y)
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
		return
	}
	dir := m.spawn.Sub(m.Pos).Scale(1 / dist)
	m.Pos = m.Pos.Add(dir.Scale(step))
}

// damagePlayer applies damage to a player. A killed player respawns at the
// world spawn with full health and mana, and monsters chasing them give up.
func (w *World) damagePlayer(source EntityID, p *Player, amount int) {
	p.HP -= amount
	killed := p.HP <= 0
	if killed {
		p.HP = p.MaxHP
		p.Mana = float64(p.MaxMana)
		p.Pos = w.spawn
		for _, m := range w.monsters {
			if m.target == p.ID {
				m.ai = aiReturning
				m.target = ""
			}
		}
	}
	w.events = append(w.events, DamageDealt{
		Source: source,
		Target: p.ID,
		Amount: amount,
		Killed: killed,
	})
}
