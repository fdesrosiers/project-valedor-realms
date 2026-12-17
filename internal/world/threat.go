package world

// Threat: each monster remembers how much each player annoyed it and chases
// whoever is on top of its threat table, like aggro in WoW.
//
//   - Damage adds threat equal to the damage dealt.
//   - Healing adds HealThreatFactor * healed amount, for the healer, to every
//     monster fighting the healed player or the healer (healing does not pull
//     monsters nobody touched).
//   - To steal aggro from the current target, a player needs more than
//     ThreatSwitchRatio times the target's threat. Without that margin two
//     players with similar threat would make the monster ping-pong.
//   - A player who dies or leaves is wiped from every threat table. A monster
//     with nobody left on its table goes home.

const (
	HealThreatFactor  = 0.5
	ThreatSwitchRatio = 1.1
)

// addThreat records threat from a player and engages an idle monster.
func (w *World) addThreat(m *Monster, id EntityID, amount float64) {
	m.threat[id] += amount
	if m.ai == aiIdle {
		m.ai = aiChasing
	}
	w.pickTarget(m)
}

// pickTarget points the monster at the top of its threat table, keeping the
// current target unless someone beats it by ThreatSwitchRatio.
// Ties are broken by ID so the outcome never depends on map order.
func (w *World) pickTarget(m *Monster) {
	var best EntityID
	bestThreat := -1.0
	for id, t := range m.threat {
		if t > bestThreat || (t == bestThreat && id < best) {
			best, bestThreat = id, t
		}
	}
	if cur, ok := m.threat[m.target]; ok && best != m.target && bestThreat <= cur*ThreatSwitchRatio {
		return // not enough to pull aggro off the current target
	}
	m.target = best // "" when the table is empty
}

// addHealThreat makes healing visible to monsters. Healing someone who is
// being attacked angers every monster fighting THAT player (or the healer):
// this is how a healer "pulls aggro" in a group. Monsters nobody touched are
// not affected.
func (w *World) addHealThreat(healer, healed EntityID, amount int) {
	if amount <= 0 {
		return
	}
	for _, m := range w.sortedMonsters() {
		if m.dead || m.ai != aiChasing {
			continue
		}
		_, fightsHealed := m.threat[healed]
		_, fightsHealer := m.threat[healer]
		if fightsHealed || fightsHealer {
			w.addThreat(m, healer, float64(amount)*HealThreatFactor)
		}
	}
}

// forgetPlayer removes a dead or departed player from every threat table.
// Monsters that were chasing them switch to the next player, or go home.
func (w *World) forgetPlayer(id EntityID) {
	for _, m := range w.monsters {
		if _, ok := m.threat[id]; !ok {
			continue
		}
		delete(m.threat, id)
		if m.ai != aiChasing {
			continue
		}
		if m.target == id {
			m.target = ""
		}
		w.pickTarget(m)
		if m.target == "" {
			w.evade(m)
		}
	}
}

// evade sends a monster home and wipes its threat table.
func (w *World) evade(m *Monster) {
	m.ai = aiReturning
	m.target = ""
	m.path = nil
	m.effects = nil // evading wipes debuffs, like in WoW
	clear(m.abilityReadyAt)
	clear(m.threat)
}

// Threat returns a monster's threat toward a player (for tests and debugging).
func (w *World) Threat(monster, player EntityID) float64 {
	if m, ok := w.monsters[monster]; ok {
		return m.threat[player]
	}
	return 0
}
