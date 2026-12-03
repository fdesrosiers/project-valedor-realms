package world

import "testing"

func TestJoin_PlayerStartsAtLevelOneWithNoXP(t *testing.T) {
	// Arrange
	w := newTestWorld(t, "#####", "#...#", "#####")

	// Act
	w.Join("p1", "Papa")

	// Assert
	p, _ := w.Player("p1")
	if p.Level != 1 || p.XP != 0 || p.XPNext != xpTable[0] {
		t.Errorf("level %d, xp %d/%d, want level 1, xp 0/%d", p.Level, p.XP, p.XPNext, xpTable[0])
	}
}

func TestKill_GivesXPToKiller(t *testing.T) {
	// Arrange
	w, wolf := newCombatWorld(t, Vec2{2.5, 1.5}, AttackDamage)

	// Act
	w.Attack("p1", wolf)

	// Assert
	if p, _ := w.Player("p1"); p.XP != KillXP {
		t.Errorf("xp = %d, want %d", p.XP, KillXP)
	}
}

func TestKill_GivesXPToEveryAttacker(t *testing.T) {
	// Arrange: two hits needed, one from each player
	w, wolf := newCombatWorld(t, Vec2{2.5, 1.5}, 2*AttackDamage)
	w.Join("p2", "Fiston")
	w.Attack("p1", wolf)

	// Act
	w.Attack("p2", wolf) // killing blow

	// Assert
	for _, id := range []EntityID{"p1", "p2"} {
		if p, _ := w.Player(id); p.XP != KillXP {
			t.Errorf("%s xp = %d, want %d", id, p.XP, KillXP)
		}
	}
}

func TestKill_ReachingThreshold_LevelsUpWithFullHealth(t *testing.T) {
	// Arrange: Papa one kill away from level 2, and hurt
	w, wolf := newCombatWorld(t, Vec2{2.5, 1.5}, AttackDamage)
	w.players["p1"].XP = xpTable[0] - KillXP
	w.players["p1"].HP = 10

	// Act
	w.Attack("p1", wolf)

	// Assert
	p, _ := w.Player("p1")
	if p.Level != 2 {
		t.Fatalf("level = %d, want 2", p.Level)
	}
	if p.MaxHP != PlayerMaxHP+HPPerLevel || p.HP != p.MaxHP {
		t.Errorf("hp = %d/%d, want full %d", p.HP, p.MaxHP, PlayerMaxHP+HPPerLevel)
	}
	found := false
	for _, e := range w.DrainEvents() {
		if e == (LeveledUp{Player: "p1", Level: 2}) {
			found = true
		}
	}
	if !found {
		t.Error("expected a LeveledUp event for p1, level 2")
	}
}

func TestAttack_HigherLevel_DealsMoreDamage(t *testing.T) {
	// Arrange
	w, wolf := newCombatWorld(t, Vec2{2.5, 1.5}, 50)
	w.players["p1"].Level = 3

	// Act
	w.Attack("p1", wolf)

	// Assert
	want := 50 - (AttackDamage + 2*DamagePerLevel)
	if hp := monsterHP(t, w, wolf); hp != want {
		t.Errorf("wolf hp = %d, want %d", hp, want)
	}
}

func TestGainXP_AtMaxLevel_StaysAtMaxLevel(t *testing.T) {
	// Arrange
	w, _ := newCombatWorld(t, Vec2{2.5, 1.5}, 50)
	p := w.players["p1"]

	// Act
	w.gainXP(p, 1_000_000)

	// Assert
	if p.Level != MaxLevel {
		t.Errorf("level = %d, want max %d", p.Level, MaxLevel)
	}
}
