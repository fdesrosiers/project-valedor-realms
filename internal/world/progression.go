package world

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

func maxHPFor(level int) int {
	return PlayerMaxHP + (level-1)*HPPerLevel
}

// xpForNextLevel returns the total XP needed for the level after this one,
// or 0 at max level.
func xpForNextLevel(level int) int {
	if level >= MaxLevel {
		return 0
	}
	return xpTable[level-1]
}

// rewardKill gives XP to every player who hit the monster, then forgets them.
func (w *World) rewardKill(m *Monster) {
	for id := range m.attackers {
		if p, ok := w.players[id]; ok {
			w.gainXP(p, m.stats.XP)
		}
	}
	clear(m.attackers)
}

func (w *World) gainXP(p *Player, amount int) {
	p.XP += amount
	for p.Level < MaxLevel && p.XP >= xpForNextLevel(p.Level) {
		p.Level++
		p.MaxHP = maxHPFor(p.Level)
		p.HP = p.MaxHP // a level up heals you, like in WoW
		w.events = append(w.events, LeveledUp{Player: p.ID, Level: p.Level})
	}
}
