package world

import (
	"errors"
	"testing"
)

// newThreatWorld returns a corridor with two mages, p1 and p2, at spawn
// (1.5, 1.5) and a wolf one tile away, in melee and bite range of both.
func newThreatWorld(t *testing.T) (*World, EntityID) {
	t.Helper()
	w := newAbilityWorld(t)
	w.JoinAs("p1", "Papa", "mage")
	w.JoinAs("p2", "Fiston", "mage")
	wolf := w.SpawnMonster("wolf", "Wolf", Vec2{2.5, 1.5}, 200)
	return w, wolf
}

func TestAttack_AddsThreatEqualToDamage(t *testing.T) {
	// Arrange
	w, wolf := newThreatWorld(t)

	// Act
	w.Attack("p1", wolf)

	// Assert
	assertNear(t, "threat", w.Threat(wolf, "p1"), AttackDamage)
	if got := w.monsters[wolf].target; got != "p1" {
		t.Errorf("target = %q, want p1", got)
	}
}

func TestThreat_HigherDamageBeyondMargin_PullsAggro(t *testing.T) {
	// Arrange: p1 opens with a melee hit (10 threat)
	w, wolf := newThreatWorld(t)
	w.Attack("p1", wolf)

	// Act: p2 fireballs for 28 threat, more than 110% of 10
	w.Cast("p2", "fireball", wolf)

	// Assert
	if got := w.monsters[wolf].target; got != "p2" {
		t.Errorf("target = %q, want p2", got)
	}
}

func TestThreat_EqualThreat_KeepsCurrentTarget(t *testing.T) {
	// Arrange: p1 hits first
	w, wolf := newThreatWorld(t)
	w.Attack("p1", wolf)

	// Act: p2 matches p1's threat exactly
	w.Attack("p2", wolf)

	// Assert
	if got := w.monsters[wolf].target; got != "p1" {
		t.Errorf("target = %q, want p1 (needs > 110%% to pull aggro)", got)
	}
}

func TestThreat_JustBelowMargin_KeepsCurrentTarget(t *testing.T) {
	// Arrange: p1 has 100 threat, p2 has 109
	w, wolf := newThreatWorld(t)
	w.Attack("p1", wolf)
	m := w.monsters[wolf]
	m.threat["p1"] = 100
	m.threat["p2"] = 100

	// Act: p2 reaches 110 = exactly 110% of p1, still not more
	w.addThreat(m, "p2", 10)

	// Assert
	if m.target != "p1" {
		t.Errorf("target = %q, want p1", m.target)
	}
}

func TestThreat_TargetDies_MonsterSwitchesToNextPlayer(t *testing.T) {
	// Arrange: p1 has aggro and one bite of HP left, p2 also hit the wolf
	w, wolf := newThreatWorld(t)
	w.players["p1"].HP = BiteDamage
	w.Attack("p1", wolf)
	w.Attack("p2", wolf)

	// Act: the killing bite
	w.Tick(0.05)

	// Assert
	m := w.monsters[wolf]
	if m.ai != aiChasing || m.target != "p2" {
		t.Errorf("ai = %d, target = %q, want chasing p2", m.ai, m.target)
	}
	if w.Threat(wolf, "p1") != 0 {
		t.Errorf("dead p1 still has threat %v", w.Threat(wolf, "p1"))
	}
}

func TestThreat_TargetLeaves_MonsterSwitchesToNextPlayer(t *testing.T) {
	// Arrange
	w, wolf := newThreatWorld(t)
	w.Attack("p1", wolf)
	w.Attack("p2", wolf)

	// Act
	w.Leave("p1")

	// Assert
	m := w.monsters[wolf]
	if m.ai != aiChasing || m.target != "p2" {
		t.Errorf("ai = %d, target = %q, want chasing p2", m.ai, m.target)
	}
}

func TestThreat_Heal_AddsThreatOnlyToEngagedMonsters(t *testing.T) {
	// Arrange: hurt p1 fights wolf; another wolf nearby was never touched
	w, wolf := newThreatWorld(t)
	other := w.SpawnMonster("wolf", "Wolf", Vec2{3.5, 1.5}, 50)
	w.Attack("p1", wolf)
	w.players["p1"].HP = 30

	// Act: Arcane Mend heals 40
	w.Cast("p1", "arcane_mend", "")

	// Assert
	assertNear(t, "engaged threat", w.Threat(wolf, "p1"), AttackDamage+40*HealThreatFactor)
	if w.Threat(other, "p1") != 0 || w.monsters[other].ai != aiIdle {
		t.Errorf("untouched wolf pulled by heal: threat %v, ai %d", w.Threat(other, "p1"), w.monsters[other].ai)
	}
}

func TestThreat_Leash_ClearsThreatTable(t *testing.T) {
	// Arrange: wolf chased far beyond its leash
	w, wolf := newThreatWorld(t)
	w.Attack("p1", wolf)
	w.monsters[wolf].Pos = Vec2{2.5 + LeashRadius + 1, 1.5}

	// Act
	w.Tick(0.05)

	// Assert
	m := w.monsters[wolf]
	if m.ai != aiReturning || len(m.threat) != 0 {
		t.Errorf("ai = %d, threat = %v, want returning with empty table", m.ai, m.threat)
	}
}

func TestSnapshot_IncludesMonsterTarget(t *testing.T) {
	// Arrange
	w, wolf := newThreatWorld(t)
	w.Attack("p2", wolf)

	// Act
	s := w.Snapshot()

	// Assert
	if s.Monsters[0].Target != "p2" {
		t.Errorf("monster target = %q, want p2", s.Monsters[0].Target)
	}
}

func TestCast_HealAtFullHealth_IsRefusedAndCostsNothing(t *testing.T) {
	// Arrange: mage at full HP
	w := newAbilityWorld(t)
	w.JoinAs("p1", "Papa", "mage")

	// Act
	err := w.Cast("p1", "arcane_mend", "")

	// Assert
	if !errors.Is(err, ErrFullHealth) {
		t.Errorf("err = %v, want ErrFullHealth", err)
	}
	p, _ := w.Player("p1")
	if p.Mana != testMage.BaseMana {
		t.Errorf("mana = %d, want untouched %d", p.Mana, testMage.BaseMana)
	}
	if _, onCD := p.Cooldowns["arcane_mend"]; onCD {
		t.Error("arcane_mend went on cooldown")
	}
	if events := w.DrainEvents(); len(events) != 0 {
		t.Errorf("events = %+v, want none", events)
	}
}
