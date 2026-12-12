package world

import (
	"errors"
	"testing"
)

var (
	testWarrior = ClassStats{
		ID:           "warrior",
		Name:         "Warrior",
		BaseHP:       120,
		HPPerLevel:   12,
		BaseMana:     50,
		ManaPerLevel: 5,
		ManaRegen:    2.0,
	}
	testMage = ClassStats{
		ID:           "mage",
		Name:         "Mage",
		BaseHP:       80,
		HPPerLevel:   8,
		BaseMana:     150,
		ManaPerLevel: 15,
		ManaRegen:    5.0,
	}
)

func newClassWorld(t *testing.T) *World {
	t.Helper()
	w := newTestWorld(t,
		"########",
		"#......#",
		"########")
	w.AddClass(testWarrior)
	w.AddClass(testMage)
	return w
}

func TestJoinAs_Warrior_GetsClassHPAndMana(t *testing.T) {
	// Arrange
	w := newClassWorld(t)

	// Act
	_, err := w.JoinAs("p1", "Papa", "warrior")

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p, ok := w.Player("p1")
	if !ok {
		t.Fatal("player p1 not found")
	}
	if p.Class != "warrior" {
		t.Errorf("class = %q, want warrior", p.Class)
	}
	if p.HP != 120 || p.MaxHP != 120 {
		t.Errorf("hp = %d/%d, want 120/120", p.HP, p.MaxHP)
	}
	if p.Mana != 50 || p.MaxMana != 50 {
		t.Errorf("mana = %d/%d, want 50/50", p.Mana, p.MaxMana)
	}
}

func TestJoinAs_UnknownClass_ReturnsErrUnknownClass(t *testing.T) {
	// Arrange
	w := newClassWorld(t)

	// Act
	_, err := w.JoinAs("p1", "Papa", "necromancer")

	// Assert
	if !errors.Is(err, ErrUnknownClass) {
		t.Errorf("err = %v, want ErrUnknownClass", err)
	}
	if _, ok := w.Player("p1"); ok {
		t.Error("player should not be added when class is unknown")
	}
}

func TestJoinAs_EmptyClass_UsesDefaultClass(t *testing.T) {
	// Arrange
	w := newClassWorld(t)

	// Act
	_, err := w.JoinAs("p1", "Papa", "")

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p, _ := w.Player("p1")
	if p.Class != DefaultClass.ID {
		t.Errorf("class = %q, want %q", p.Class, DefaultClass.ID)
	}
	if p.HP != DefaultClass.BaseHP || p.MaxHP != DefaultClass.BaseHP {
		t.Errorf("hp = %d/%d, want %d/%d", p.HP, p.MaxHP, DefaultClass.BaseHP, DefaultClass.BaseHP)
	}
	if p.Mana != DefaultClass.BaseMana || p.MaxMana != DefaultClass.BaseMana {
		t.Errorf("mana = %d/%d, want %d/%d", p.Mana, p.MaxMana, DefaultClass.BaseMana, DefaultClass.BaseMana)
	}
}

func TestLevelUp_UsesClassGrowth(t *testing.T) {
	// Arrange: mage hurt and out of mana, one kill away from level 2
	w := newClassWorld(t)
	w.JoinAs("p1", "Papa", "mage")
	wolf := w.SpawnMonster("wolf", "Wolf", Vec2{2.5, 1.5}, AttackDamage)
	w.players["p1"].XP = xpTable[0] - KillXP
	w.players["p1"].HP = 10
	w.players["p1"].Mana = 5

	// Act
	w.Attack("p1", wolf)

	// Assert
	p, _ := w.Player("p1")
	if p.Level != 2 {
		t.Fatalf("level = %d, want 2", p.Level)
	}
	if p.HP != 88 || p.MaxHP != 88 {
		t.Errorf("hp = %d/%d, want 88/88", p.HP, p.MaxHP)
	}
	if p.Mana != 165 || p.MaxMana != 165 {
		t.Errorf("mana = %d/%d, want 165/165", p.Mana, p.MaxMana)
	}
}

func TestTick_RegeneratesMana(t *testing.T) {
	// Arrange
	w := newClassWorld(t)
	w.JoinAs("p1", "Papa", "mage")
	w.players["p1"].Mana = 0

	// Act
	w.Tick(2.0) // 5.0 mana/s * 2.0s = 10

	// Assert
	p, _ := w.Player("p1")
	if p.Mana != 10 {
		t.Errorf("mana = %d, want 10", p.Mana)
	}
}

func TestTick_ManaDoesNotExceedMax(t *testing.T) {
	// Arrange
	w := newClassWorld(t)
	w.JoinAs("p1", "Papa", "warrior")

	// Act
	w.Tick(60.0)

	// Assert
	p, _ := w.Player("p1")
	if p.Mana != p.MaxMana {
		t.Errorf("mana = %d, want max %d", p.Mana, p.MaxMana)
	}
}
