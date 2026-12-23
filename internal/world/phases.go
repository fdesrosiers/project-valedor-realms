package world

// Phases: a monster that fights differently as its health drops.
//
//	phase 0 (its normal stats) --HP below 30%--> "Enraged" --HP below ...--> ...
//
// A phase is DATA: "below this share of HP, replace these stats". The code
// knows nothing about Fenrir or about being enraged. A new boss, or a third
// phase, is only JSON: that is the Open/Closed principle at work, and it is
// worth it here because we know exactly what varies from one boss to the next.
//
// How it is applied: every other file reads m.stats (bite damage, speed,
// abilities...). Changing phase replaces m.stats by a modified copy of m.base,
// so none of those files need to know that phases exist.
//
// Phases only go forward during a fight. Going home or respawning, which also
// restore full health, bring the monster back to its normal stats.

// MonsterPhase describes one phase. Zero values keep the monster's normal stat.
type MonsterPhase struct {
	Name         string
	BelowHP      float64 // starts when HP drops below this share of MaxHP (0..1)
	Speed        float64
	BiteDamage   int
	BiteCooldown float64
	Abilities    []MonsterAbility // replaces the whole list; nil keeps it
}

// updatePhase moves a monster to the phase matching its health. One big hit may
// cross several thresholds at once, so this is a loop.
func (w *World) updatePhase(m *Monster) {
	if m.ai == aiReturning {
		return // the fight is over, it is about to be healed
	}
	for m.phase < len(m.base.Phases) {
		next := m.base.Phases[m.phase]
		if float64(m.HP) >= next.BelowHP*float64(m.MaxHP) {
			return
		}
		m.phase++
		m.stats = m.base.with(next)
	}
}

// resetPhase brings back the normal stats.
func (m *Monster) resetPhase() {
	m.phase = 0
	m.stats = m.base
}

// phaseName is the current phase, "" for the normal one.
func (m *Monster) phaseName() string {
	if m.phase == 0 {
		return ""
	}
	return m.base.Phases[m.phase-1].Name
}

// with returns a copy of the stats with a phase's changes applied. The receiver
// is a value, not a pointer: the original cannot be modified by mistake.
func (s MonsterStats) with(p MonsterPhase) MonsterStats {
	if p.Speed > 0 {
		s.Speed = p.Speed
	}
	if p.BiteDamage > 0 {
		s.BiteDamage = p.BiteDamage
	}
	if p.BiteCooldown > 0 {
		s.BiteCooldown = p.BiteCooldown
	}
	if p.Abilities != nil {
		s.Abilities = p.Abilities
	}
	return s
}
