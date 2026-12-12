package world

import (
	"errors"
	"testing"
)

var (
	testFireball = Ability{
		ID:       "fireball",
		Name:     "Fireball",
		Kind:     AbilityDamage,
		ManaCost: 25,
		Cooldown: 2.5,
		Range:    7.0,
		Power:    28,
	}
	testFrostNova = Ability{
		ID:       "frost_nova",
		Name:     "Frost Nova",
		Kind:     AbilityAoE,
		ManaCost: 35,
		Cooldown: 8.0,
		Range:    3.5,
		Power:    22,
	}
	testArcaneMend = Ability{
		ID:       "arcane_mend",
		Name:     "Arcane Mend",
		Kind:     AbilityHeal,
		ManaCost: 30,
		Cooldown: 10.0,
		Power:    40,
	}
)

func newAbilityWorld(t *testing.T) *World {
	t.Helper()
	w := newTestWorld(t,
		"############",
		"#..........#",
		"############")
	mage := testMage
	mage.Abilities = []Ability{testFireball, testFrostNova, testArcaneMend}
	w.AddClass(mage)
	w.AddClass(testWarrior)
	return w
}

func TestCast_Fireball_DealsRangedDamageAndSpendsMana(t *testing.T) {
	// Arrange: mage at (1.5, 1.5), wolf 5 tiles away (in fireball range, out of melee range)
	w := newAbilityWorld(t)
	w.JoinAs("p1", "Papa", "mage")
	wolf := w.SpawnMonster("wolf", "Wolf", Vec2{6.5, 1.5}, 50)

	// Act
	err := w.Cast("p1", "fireball", wolf)

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if w.monsters[wolf].HP != 50-28 {
		t.Errorf("wolf hp = %d, want %d", w.monsters[wolf].HP, 50-28)
	}
	p, _ := w.Player("p1")
	if p.Mana != testMage.BaseMana-25 {
		t.Errorf("mana = %d, want %d", p.Mana, testMage.BaseMana-25)
	}
	if p.Cooldowns["fireball"] <= 0 {
		t.Errorf("fireball cooldown = %v, want > 0", p.Cooldowns["fireball"])
	}
	events := w.DrainEvents()
	if len(events) != 2 {
		t.Fatalf("got %d events, want 2 (AbilityCast + DamageDealt): %+v", len(events), events)
	}
	if _, ok := events[0].(AbilityCast); !ok {
		t.Errorf("events[0] = %T, want AbilityCast", events[0])
	}
	if dmg, ok := events[1].(DamageDealt); !ok || dmg.Amount != 28 {
		t.Errorf("events[1] = %+v, want DamageDealt(28)", events[1])
	}
}

func TestCast_NotEnoughMana_ReturnsErrorAndChangesNothing(t *testing.T) {
	// Arrange
	w := newAbilityWorld(t)
	w.JoinAs("p1", "Papa", "mage")
	w.players["p1"].Mana = 10
	wolf := w.SpawnMonster("wolf", "Wolf", Vec2{3.5, 1.5}, 50)

	// Act
	err := w.Cast("p1", "fireball", wolf)

	// Assert
	if !errors.Is(err, ErrNotEnoughMana) {
		t.Errorf("err = %v, want ErrNotEnoughMana", err)
	}
	if w.monsters[wolf].HP != 50 {
		t.Errorf("wolf hp = %d, want 50", w.monsters[wolf].HP)
	}
	if len(w.DrainEvents()) != 0 {
		t.Error("expected no events on failed cast")
	}
}

func TestCast_OnCooldown_ReturnsErrOnCooldown(t *testing.T) {
	// Arrange
	w := newAbilityWorld(t)
	w.JoinAs("p1", "Papa", "mage")
	wolf := w.SpawnMonster("wolf", "Wolf", Vec2{3.5, 1.5}, 100)
	if err := w.Cast("p1", "fireball", wolf); err != nil {
		t.Fatalf("first cast failed: %v", err)
	}

	// Act
	err := w.Cast("p1", "fireball", wolf)

	// Assert
	if !errors.Is(err, ErrOnCooldown) {
		t.Errorf("err = %v, want ErrOnCooldown", err)
	}
}

func TestCast_CooldownsAreIndependentPerAbility(t *testing.T) {
	// Arrange: fireball is on cooldown, frost_nova should still be ready
	w := newAbilityWorld(t)
	w.JoinAs("p1", "Papa", "mage")
	wolf := w.SpawnMonster("wolf", "Wolf", Vec2{3.5, 1.5}, 100)
	w.Cast("p1", "fireball", wolf)

	// Act
	err := w.Cast("p1", "frost_nova", "")

	// Assert
	if err != nil {
		t.Errorf("expected frost_nova to be usable while fireball is on cooldown, got %v", err)
	}
}

func TestCast_OutOfRange_ReturnsErrOutOfRangeAndKeepsMana(t *testing.T) {
	// Arrange: wolf 9 tiles away (> 7.0 fireball range)
	w := newAbilityWorld(t)
	w.JoinAs("p1", "Papa", "mage")
	wolf := w.SpawnMonster("wolf", "Wolf", Vec2{10.5, 1.5}, 50)

	// Act
	err := w.Cast("p1", "fireball", wolf)

	// Assert
	if !errors.Is(err, ErrOutOfRange) {
		t.Errorf("err = %v, want ErrOutOfRange", err)
	}
	p, _ := w.Player("p1")
	if p.Mana != testMage.BaseMana {
		t.Errorf("mana = %d, want full %d", p.Mana, testMage.BaseMana)
	}
}

func TestCast_UnknownAbility_ReturnsErrUnknownAbility(t *testing.T) {
	// Arrange: warrior does not have fireball
	w := newAbilityWorld(t)
	w.JoinAs("p1", "Papa", "warrior")
	wolf := w.SpawnMonster("wolf", "Wolf", Vec2{2.5, 1.5}, 50)

	// Act
	err := w.Cast("p1", "fireball", wolf)

	// Assert
	if !errors.Is(err, ErrUnknownAbility) {
		t.Errorf("err = %v, want ErrUnknownAbility", err)
	}
}

func TestCast_AoE_HitsOnlyMonstersInRange(t *testing.T) {
	// Arrange: two wolves in range (<= 3.5), one far away
	w := newAbilityWorld(t)
	w.JoinAs("p1", "Papa", "mage")
	near1 := w.SpawnMonster("wolf", "Wolf 1", Vec2{2.5, 1.5}, 50)
	near2 := w.SpawnMonster("wolf", "Wolf 2", Vec2{4.5, 1.5}, 50)
	far := w.SpawnMonster("wolf", "Wolf 3", Vec2{9.5, 1.5}, 50)

	// Act
	err := w.Cast("p1", "frost_nova", "")

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if w.monsters[near1].HP != 50-22 || w.monsters[near2].HP != 50-22 {
		t.Errorf("near wolves hp = (%d, %d), want (%d, %d)",
			w.monsters[near1].HP, w.monsters[near2].HP, 50-22, 50-22)
	}
	if w.monsters[far].HP != 50 {
		t.Errorf("far wolf hp = %d, want 50", w.monsters[far].HP)
	}
}

func TestCast_Heal_RestoresHPUpToMaxAndRecordsHealedEvent(t *testing.T) {
	// Arrange: hurt mage (30 / 80 HP)
	w := newAbilityWorld(t)
	w.JoinAs("p1", "Papa", "mage")
	w.players["p1"].HP = 30

	// Act
	err := w.Cast("p1", "arcane_mend", "")

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p, _ := w.Player("p1")
	if p.HP != 70 {
		t.Errorf("hp = %d, want 70", p.HP)
	}
	events := w.DrainEvents()
	if len(events) != 2 {
		t.Fatalf("got %d events, want 2: %+v", len(events), events)
	}
	if h, ok := events[1].(Healed); !ok || h.Amount != 40 || h.Target != "p1" {
		t.Errorf("events[1] = %+v, want Healed(p1, 40)", events[1])
	}
}

func TestCast_Heal_CapsAtMaxHP(t *testing.T) {
	// Arrange: mage missing only 10 HP
	w := newAbilityWorld(t)
	w.JoinAs("p1", "Papa", "mage")
	w.players["p1"].HP = testMage.BaseHP - 10

	// Act
	w.Cast("p1", "arcane_mend", "")

	// Assert
	p, _ := w.Player("p1")
	if p.HP != testMage.BaseHP {
		t.Errorf("hp = %d, want max %d", p.HP, testMage.BaseHP)
	}
	events := w.DrainEvents()
	if h, ok := events[1].(Healed); !ok || h.Amount != 10 {
		t.Errorf("events[1] = %+v, want Healed(amount=10)", events[1])
	}
}
