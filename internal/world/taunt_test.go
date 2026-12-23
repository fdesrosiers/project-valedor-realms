package world

import (
	"errors"
	"testing"
)

// newTauntWorld returns a mage (p1) and a tank (p2) next to a wolf.
func newTauntWorld(t *testing.T) (*World, *Monster) {
	t.Helper()
	w := newAbilityWorld(t)
	tank := testWarrior
	tank.ID = "tank"
	tank.Abilities = []Ability{{ID: "taunt", Name: "Taunt", Kind: AbilityTaunt, Cooldown: 8, Range: 6}}
	w.AddClass(tank)
	w.JoinAs("p1", "Papa", "mage")
	w.JoinAs("p2", "Fiston", "tank")
	return w, w.monsters[w.SpawnMonster("wolf", "Wolf", Vec2{2.5, 1.5}, 500)]
}

func TestTaunt_StealsAggroAndKeepsIt(t *testing.T) {
	// Arrange: the mage has a big lead
	w, wolf := newTauntWorld(t)
	w.addThreat(wolf, "p1", 100)

	// Act
	err := w.Cast("p2", "taunt", wolf.ID)
	w.Tick(0.05) // pickTarget runs again

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if wolf.target != "p2" {
		t.Errorf("target = %q, want p2", wolf.target)
	}
	assertNear(t, "tank threat", w.Threat(wolf.ID, "p2"), 100)
}

func TestTaunt_OthersCanPullAgainAboveMargin(t *testing.T) {
	// Arrange
	w, wolf := newTauntWorld(t)
	w.addThreat(wolf, "p1", 100)
	w.Cast("p2", "taunt", wolf.ID)

	// Act + Assert: 110 is exactly the margin, not enough
	w.addThreat(wolf, "p1", 10)
	if wolf.target != "p2" {
		t.Errorf("target = %q, want p2 at 110%%", wolf.target)
	}
	w.addThreat(wolf, "p1", 1)
	if wolf.target != "p1" {
		t.Errorf("target = %q, want p1 above 110%%", wolf.target)
	}
}

func TestTaunt_IdleMonster_PullsIt(t *testing.T) {
	// Arrange
	w, wolf := newTauntWorld(t)

	// Act
	w.Cast("p2", "taunt", wolf.ID)

	// Assert
	if wolf.ai != aiChasing || wolf.target != "p2" {
		t.Errorf("ai = %d target = %q, want chasing p2", wolf.ai, wolf.target)
	}
}

func TestTaunt_Refused_StartsNoCooldown(t *testing.T) {
	cases := []struct {
		name    string
		arrange func(w *World, m *Monster)
		want    error
	}{
		{"too far", func(w *World, m *Monster) { m.Pos = Vec2{9.5, 1.5} }, ErrOutOfRange},
		{"evading", func(w *World, m *Monster) { w.evade(m) }, ErrTargetNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			w, wolf := newTauntWorld(t)
			tc.arrange(w, wolf)

			// Act
			err := w.Cast("p2", "taunt", wolf.ID)

			// Assert
			if !errors.Is(err, tc.want) {
				t.Errorf("err = %v, want %v", err, tc.want)
			}
			if p, _ := w.Player("p2"); p.Cooldowns["taunt"] != 0 {
				t.Error("a refused taunt must not start its cooldown")
			}
		})
	}
}

// newForcedTauntWorld: the tank has just taunted for 3s, and the mage already
// has far more than 110% of the tank's threat.
func newForcedTauntWorld(t *testing.T) (*World, *Monster) {
	t.Helper()
	w, wolf := newTauntWorld(t)
	w.players["p2"].class.Abilities[0].Effect = &EffectSpec{Kind: EffectTaunt, Duration: 3}
	if err := w.Cast("p2", "taunt", wolf.ID); err != nil {
		t.Fatalf("arrange: %v", err)
	}
	w.addThreat(wolf, "p1", 1000)
	return w, wolf
}

func TestForcedTaunt_HoldsUntilDeadline(t *testing.T) {
	// Arrange
	w, wolf := newForcedTauntWorld(t)

	// Act + Assert: just before the deadline, still on the tank
	w.Tick(2.9)
	if wolf.target != "p2" {
		t.Errorf("at 2.9s: target = %q, want p2", wolf.target)
	}

	// Act + Assert: at the deadline, normal threat rules are back
	w.Tick(0.1)
	if wolf.target != "p1" {
		t.Errorf("at 3s: target = %q, want p1", wolf.target)
	}
}

func TestForcedTaunt_TaunterDies_FreesMonster(t *testing.T) {
	// Arrange
	w, wolf := newForcedTauntWorld(t)

	// Act
	w.damagePlayer(wolf.ID, w.players["p2"], 9999)

	// Assert
	if wolf.target != "p1" {
		t.Errorf("target = %q, want p1", wolf.target)
	}
}

func TestForcedTaunt_SecondTaunterTakesOver(t *testing.T) {
	// Arrange
	w, wolf := newForcedTauntWorld(t)
	w.JoinAs("p3", "Maman", "tank")

	// Act: same ability ID, so the effect is refreshed with a new source
	w.Tick(1)
	w.Cast("p3", "taunt", wolf.ID)
	w.Tick(0.05)

	// Assert
	if wolf.target != "p3" {
		t.Errorf("target = %q, want p3", wolf.target)
	}
}
