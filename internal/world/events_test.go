package world

import "testing"

func TestAttack_InRange_RecordsDamageEvent(t *testing.T) {
	// Arrange
	w, wolf := newCombatWorld(t, Vec2{2.5, 1.5}, 50)

	// Act
	w.Attack("p1", wolf)

	// Assert
	events := w.DrainEvents()
	if len(events) != 1 {
		t.Fatalf("got %d events, want 1", len(events))
	}
	want := DamageDealt{Source: "p1", Target: wolf, Amount: AttackDamage, Killed: false}
	if events[0] != want {
		t.Errorf("event = %+v, want %+v", events[0], want)
	}
}

func TestAttack_KillingBlow_EventIsMarkedKilled(t *testing.T) {
	// Arrange
	w, wolf := newCombatWorld(t, Vec2{2.5, 1.5}, AttackDamage)

	// Act
	w.Attack("p1", wolf)

	// Assert
	events := w.DrainEvents()
	dmg, ok := events[0].(DamageDealt)
	if !ok || !dmg.Killed {
		t.Errorf("event = %+v, want DamageDealt with Killed=true", events[0])
	}
}

func TestAttack_Refused_RecordsNoEvent(t *testing.T) {
	// Arrange
	w, wolf := newCombatWorld(t, Vec2{5.5, 1.5}, 50)

	// Act
	w.Attack("p1", wolf)

	// Assert
	if events := w.DrainEvents(); len(events) != 0 {
		t.Errorf("got %d events, want 0", len(events))
	}
}

func TestDrainEvents_SecondCallReturnsNothing(t *testing.T) {
	// Arrange
	w, wolf := newCombatWorld(t, Vec2{2.5, 1.5}, 50)
	w.Attack("p1", wolf)
	w.DrainEvents()

	// Act
	events := w.DrainEvents()

	// Assert
	if len(events) != 0 {
		t.Errorf("got %d events, want 0", len(events))
	}
}
