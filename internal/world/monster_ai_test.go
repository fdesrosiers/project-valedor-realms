package world

import "testing"

// newAIWorld returns a long corridor with Papa at (1.5, 1.5) and a wolf at wolfPos.
func newAIWorld(t *testing.T, wolfPos Vec2) (*World, EntityID) {
	t.Helper()
	w := newTestWorld(t,
		"####################",
		"#..................#",
		"####################")
	w.Join("p1", "Papa")
	wolf := w.SpawnMonster("wolf", "Wolf", wolfPos, 50)
	return w, wolf
}

func playerHP(t *testing.T, w *World) int {
	t.Helper()
	p, ok := w.Player("p1")
	if !ok {
		t.Fatal("player p1 not found")
	}
	return p.HP
}

func TestTick_IdleMonster_DoesNotMove(t *testing.T) {
	// Arrange
	w, wolf := newAIWorld(t, Vec2{5.5, 1.5})

	// Act
	w.Tick(1.0)

	// Assert
	assertNear(t, "x", w.monsters[wolf].Pos.X, 5.5)
}

func TestAttack_MonsterInBiteRange_BitesBack(t *testing.T) {
	// Arrange
	w, wolf := newAIWorld(t, Vec2{2.5, 1.5}) // 1 tile away: in bite range
	w.Attack("p1", wolf)
	w.DrainEvents()

	// Act
	w.Tick(0.05)

	// Assert
	if hp := playerHP(t, w); hp != PlayerMaxHP-BiteDamage {
		t.Errorf("player hp = %d, want %d", hp, PlayerMaxHP-BiteDamage)
	}
	events := w.DrainEvents()
	want := DamageDealt{Source: wolf, Target: "p1", Amount: BiteDamage, Killed: false}
	if len(events) != 1 || events[0] != want {
		t.Errorf("events = %+v, want [%+v]", events, want)
	}
}

func TestTick_ChasingMonster_MovesTowardTarget(t *testing.T) {
	// Arrange: 1.4 tiles away, in attack range but not in bite range
	w, wolf := newAIWorld(t, Vec2{2.9, 1.5})
	w.Attack("p1", wolf)

	// Act
	w.Tick(0.05)

	// Assert
	if x := w.monsters[wolf].Pos.X; x >= 2.9 {
		t.Errorf("wolf x = %.3f, expected it to move toward the player", x)
	}
}

func TestTick_ChasingMonster_BitesOncePerCooldown(t *testing.T) {
	// Arrange
	w, wolf := newAIWorld(t, Vec2{2.5, 1.5})
	w.Attack("p1", wolf)

	// Act
	w.Tick(0.05)
	w.Tick(0.05)

	// Assert
	if hp := playerHP(t, w); hp != PlayerMaxHP-BiteDamage {
		t.Errorf("player hp = %d, want %d (one bite only)", hp, PlayerMaxHP-BiteDamage)
	}
}

func TestTick_MonsterBeyondLeash_ReturnsHomeWithFullHealth(t *testing.T) {
	// Arrange: hit the wolf, then pretend it chased far beyond its leash
	w, wolf := newAIWorld(t, Vec2{2.9, 1.5})
	w.Attack("p1", wolf)
	w.monsters[wolf].Pos = Vec2{2.9 + LeashRadius + 1, 1.5}

	// Act
	w.Tick(0.05) // notices the leash, starts returning
	w.Tick(5.0)  // long enough to walk home

	// Assert
	m := w.monsters[wolf]
	assertNear(t, "x", m.Pos.X, 2.9)
	if m.HP != m.MaxHP {
		t.Errorf("wolf hp = %d, want full %d", m.HP, m.MaxHP)
	}
}

func TestTick_TargetLeaves_MonsterHealsAndGoesIdle(t *testing.T) {
	// Arrange
	w, wolf := newAIWorld(t, Vec2{2.9, 1.5})
	w.Attack("p1", wolf)
	w.Leave("p1")

	// Act
	w.Tick(0.05) // target gone: start returning
	w.Tick(0.05) // already at spawn: heal and go idle

	// Assert
	m := w.monsters[wolf]
	if m.HP != m.MaxHP || m.ai != aiIdle {
		t.Errorf("wolf hp = %d, ai = %d, want full health and idle", m.HP, m.ai)
	}
}

func TestTick_PlayerKilled_RespawnsAtSpawnWithFullHealth(t *testing.T) {
	// Arrange: Papa away from spawn with just enough HP for one bite
	w, wolf := newAIWorld(t, Vec2{4.5, 1.5})
	w.players["p1"].Pos = Vec2{3.5, 1.5}
	w.players["p1"].HP = BiteDamage
	w.Attack("p1", wolf)
	w.DrainEvents()

	// Act
	w.Tick(0.05)

	// Assert
	p, _ := w.Player("p1")
	if p.HP != PlayerMaxHP {
		t.Errorf("player hp = %d, want full %d", p.HP, PlayerMaxHP)
	}
	assertNear(t, "x", p.Pos.X, 1.5)
	events := w.DrainEvents()
	if dmg, ok := events[0].(DamageDealt); !ok || !dmg.Killed || dmg.Target != "p1" {
		t.Errorf("event = %+v, want DamageDealt killing p1", events[0])
	}
}

func TestTick_PlayerKilled_MonsterStopsChasing(t *testing.T) {
	// Arrange
	w, wolf := newAIWorld(t, Vec2{4.5, 1.5})
	w.players["p1"].Pos = Vec2{3.5, 1.5}
	w.players["p1"].HP = BiteDamage
	w.Attack("p1", wolf)
	w.Tick(0.05) // the killing bite

	// Act
	w.Tick(10.0)

	// Assert: the wolf went home instead of hunting Papa at spawn
	if hp := playerHP(t, w); hp != PlayerMaxHP {
		t.Errorf("player hp = %d, want %d (no more bites)", hp, PlayerMaxHP)
	}
}

func TestTick_PlayerKilled_RespawnsWithFullMana(t *testing.T) {
	// Arrange: Papa away from spawn, low HP and empty mana
	w, wolf := newAIWorld(t, Vec2{4.5, 1.5})
	w.players["p1"].Pos = Vec2{3.5, 1.5}
	w.players["p1"].HP = BiteDamage
	w.players["p1"].Mana = 0
	w.Attack("p1", wolf)

	// Act
	w.Tick(0.05)

	// Assert
	p, _ := w.Player("p1")
	if p.Mana != p.MaxMana {
		t.Errorf("player mana = %d, want full %d", p.Mana, p.MaxMana)
	}
}
