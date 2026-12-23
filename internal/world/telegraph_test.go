package world

import "testing"

var testSlam = MonsterAbility{
	ID: "slam", Name: "Slam", Kind: MonsterSlam, Cooldown: 9,
	Range: 2.5, CastTime: 1.5, Radius: 2, Power: 40,
}

// newSlamWorld returns a corridor with p1 two tiles left of an alpha that has
// just started winding up a slam on p1's position, (5.5, 1.5).
func newSlamWorld(t *testing.T) (*World, *Monster) {
	t.Helper()
	w, alpha := newEliteWorld(t, testSlam)
	w.players["p1"].Pos = Vec2{5.5, 1.5}
	w.addThreat(alpha, "p1", 1)
	w.Tick(0.05)
	if alpha.cast == nil {
		t.Fatal("arrange: the alpha should be winding up")
	}
	return w, alpha
}

func TestSlam_WindUp_HurtsNobodyAndRootsMonster(t *testing.T) {
	// Arrange
	w, alpha := newSlamWorld(t)
	start := alpha.Pos

	// Act: almost the whole wind-up
	w.Tick(1.4)

	// Assert
	if hp := w.players["p1"].HP; hp != PlayerMaxHP {
		t.Errorf("hp = %d, want %d before the impact", hp, PlayerMaxHP)
	}
	if alpha.Pos != start {
		t.Errorf("alpha moved from %v to %v during the wind-up", start, alpha.Pos)
	}
}

func TestSlam_StayingInZone_GetsHitOnce(t *testing.T) {
	// Arrange
	w, alpha := newSlamWorld(t)

	// Act: impact, then one more tick
	w.Tick(1.5)
	w.Tick(0.05)

	// Assert
	if hp := w.players["p1"].HP; hp != PlayerMaxHP-40 {
		t.Errorf("hp = %d, want %d", hp, PlayerMaxHP-40)
	}
	if alpha.cast != nil {
		t.Error("the cast should be over")
	}
}

func TestSlam_LeavingZone_DodgesIt(t *testing.T) {
	// Arrange
	w, _ := newSlamWorld(t)

	// Act: run at normal speed, in real 50 ms ticks, past the impact
	for seq := range uint64(31) {
		w.QueueInput("p1", seq+1, Vec2{X: -1})
		w.Tick(0.05)
	}

	// Assert: the zone did not follow the player
	if hp := w.players["p1"].HP; hp != PlayerMaxHP {
		t.Errorf("hp = %d, want %d: the slam should have missed", hp, PlayerMaxHP)
	}
}

func TestSlam_HitsBystandersInZone(t *testing.T) {
	// Arrange: p2 never touched the alpha, but walks into the zone
	w, _ := newSlamWorld(t)
	w.Join("p2", "Fiston")
	w.players["p2"].Pos = Vec2{4.5, 1.5}

	// Act
	w.Tick(1.5)

	// Assert
	if hp := w.players["p2"].HP; hp != PlayerMaxHP-40 {
		t.Errorf("p2 hp = %d, want %d", hp, PlayerMaxHP-40)
	}
}

func TestSlam_KillingItsOnlyTarget_StillHitsTheOthers(t *testing.T) {
	// Arrange: p1 dies, which empties the threat table and sends the alpha
	// home in the middle of the impact
	w, alpha := newSlamWorld(t)
	w.players["p1"].HP = 10
	w.Join("p2", "Fiston")
	w.players["p2"].Pos = Vec2{4.5, 1.5}

	// Act
	w.Tick(1.5)

	// Assert
	if hp := w.players["p2"].HP; hp != PlayerMaxHP-40 {
		t.Errorf("p2 hp = %d, want %d", hp, PlayerMaxHP-40)
	}
	if alpha.ai != aiReturning {
		t.Errorf("ai = %d, want returning", alpha.ai)
	}
}

func TestSlam_Cancelled_HitsNobody(t *testing.T) {
	cases := []struct {
		name   string
		cancel func(w *World, m *Monster)
	}{
		{"stunned", func(w *World, m *Monster) {
			w.applyEffect(&m.Entity, "bash", EffectSpec{Kind: EffectStun, Duration: 1}, "p1")
			w.Tick(0.05)
		}},
		{"killed", func(w *World, m *Monster) { w.hitMonster(w.players["p1"], m, m.HP) }},
		{"evading", func(w *World, m *Monster) { w.evade(m) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			w, alpha := newSlamWorld(t)

			// Act
			tc.cancel(w, alpha)

			// Assert
			if alpha.cast != nil {
				t.Fatal("the wind-up should be cancelled")
			}
			w.Tick(1.5)
			for _, e := range w.DrainEvents() {
				if used, ok := e.(MonsterAbilityUsed); ok {
					t.Errorf("the slam landed anyway: %+v", used)
				}
			}
		})
	}
}

func TestSlam_TargetStunned_WaitsToBeFair(t *testing.T) {
	// Arrange
	w, alpha := newEliteWorld(t, testSlam)
	p := w.players["p1"]
	p.Pos = Vec2{5.5, 1.5}
	w.applyEffect(&p.Entity, "charge", EffectSpec{Kind: EffectStun, Duration: 1}, alpha.ID)
	w.addThreat(alpha, "p1", 1)

	// Act
	w.Tick(0.05)

	// Assert
	if alpha.cast != nil {
		t.Error("should not telegraph at a stunned player")
	}
}

func TestSnapshot_ExposesCastProgress(t *testing.T) {
	// Arrange
	w, _ := newSlamWorld(t)
	w.Tick(0.5)

	// Act
	c := w.Snapshot().Monsters[0].Cast

	// Assert
	if c == nil {
		t.Fatal("cast missing from the snapshot")
	}
	assertNear(t, "remaining", c.Remaining, 1.0)
	assertNear(t, "duration", c.Duration, 1.5)
	assertNear(t, "zone x", c.Center.X, 5.5)
}
