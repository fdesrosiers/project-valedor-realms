package world

import "slices"

// Progression: XP from kills, levels from a table.

const (
	KillXP         = 25 // XP each attacker gets when a monster dies
	HPPerLevel     = 10 // max HP gained per level
	DamagePerLevel = 2  // attack damage gained per level
)

// xpTable[i] is the total XP needed to reach level i+2.
// Level 2 at 100 XP, level 3 at 250, ... Data, not code: add a line, get a level.
var xpTable = []int{100, 250, 450, 700, 1000}

// MaxLevel is the highest level a player can reach.
var MaxLevel = len(xpTable) + 1

// LeveledUp is recorded when a player reaches a new level.
type LeveledUp struct {
	Player EntityID
	Level  int
}

func attackDamage(level int) int {
	return AttackDamage + (level-1)*DamagePerLevel
}

// xpForNextLevel returns the total XP needed for the level after this one,
// or 0 at max level.
func xpForNextLevel(level int) int {
	if level >= MaxLevel {
		return 0
	}
	return xpTable[level-1]
}

// rewardKill gives XP to every player who hit the monster AND to their party
// members standing within PartyXPRange of the kill (so a healer who never hit
// the wolf still progresses). Everyone eligible gets the full amount.
//
// Players are rewarded in ID order: several may level up at once, and the
// order of LeveledUp events must not depend on Go's random map iteration.
func (w *World) rewardKill(m *Monster) {
	eligible := make(map[EntityID]*Player)
	for id := range m.attackers {
		p, ok := w.players[id]
		if !ok {
			continue // the attacker left the game
		}
		eligible[id] = p
		if p.party == nil {
			continue
		}
		for _, mid := range p.party.Members {
			if mate, ok := w.players[mid]; ok && mate.Pos.Dist(m.Pos) <= PartyXPRange {
				eligible[mid] = mate
			}
		}
	}
	ids := make([]EntityID, 0, len(eligible))
	for id := range eligible {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		w.gainXP(eligible[id], m.stats.XP)
		w.creditKill(eligible[id], m.Kind) // same credit rule for quests, see quests.go
	}
	clear(m.attackers)
}

func (w *World) gainXP(p *Player, amount int) {
	p.XP += amount
	for p.Level < MaxLevel && p.XP >= xpForNextLevel(p.Level) {
		p.Level++
		w.recalcStats(p) // class growth + equipment bonuses
		p.HP = p.MaxHP   // a level up heals you, like in WoW
		p.Mana = float64(p.MaxMana)
		w.events = append(w.events, LeveledUp{Player: p.ID, Level: p.Level})
		// A new level can unlock quests (minLevel): refresh the quest log.
		w.events = append(w.events, QuestsChanged{Player: p.ID})
	}
}
