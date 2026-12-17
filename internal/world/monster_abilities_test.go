package world

import "testing"

var (
	testHowl   = MonsterAbility{ID: "howl", Name: "Howl", Kind: MonsterHowl, Cooldown: 30, Range: 6}
	testCharge = MonsterAbility{
		ID: "charge", Name: "Charge", Kind: MonsterCharge, Cooldown: 12, MinRange: 3, Range: 8, Power: 10,
		Effect: &EffectSpec{Kind: EffectStun, Duration: 1},
	}
)

func newEliteWorld(t *testing.T, abilities ...MonsterAbility) (*World, *Monster) {
	t.Helper()
	w := newTestWorld(t,
		"######################",
		"#....................#",
		"######################")
	w.Join("p1", "Papa")
	id := w.Spawn(MonsterStats{
		Kind: "alpha_wolf", Name: "Alpha Wolf", MaxHP: 300, Speed: MonsterSpeed,
		BiteDamage: BiteDamage, BiteRange: BiteRange, BiteCooldown: BiteCooldown,
		LeashRadius: 20, XP: 80, RespawnDelay: 45, Elite: true, Abilities: abilities,
	}, Vec2{7.5, 1.5})
	return w, w.monsters[id]
}

func TestCharge_TargetFarAway_DashesHitsAndStuns(t *testing.T) {
	// Arrange: Papa 6 tiles away (between MinRange 3 and Range 8)
	w, alpha := newEliteWorld(t, testCharge)
	w.addThreat(alpha, "p1", 1)

	// Act
	w.Tick(0.05)

	// Assert
	p := w.players["p1"]
	assertNear(t, "alpha x", alpha.Pos.X, 1.5+chargeStopDistance)
	if p.HP != PlayerMaxHP-10 {
		t.Errorf("player hp = %d, want %d", p.HP, PlayerMaxHP-10)
	}
	if !p.stunned() {
		t.Error("player should be stunned")
	}
}

func TestCharge_TargetTooClose_DoesNotCharge(t *testing.T) {
	// Arrange: Papa 2 tiles away, below MinRange
	w, alpha := newEliteWorld(t, testCharge)
	w.players["p1"].Pos = Vec2{5.5, 1.5}
	w.addThreat(alpha, "p1", 1)

	// Act
	w.Tick(0.05)

	// Assert
	if _, ready := alpha.abilityReadyAt["charge"]; ready {
		t.Error("charge used although the target was too close")
	}
}

func TestCharge_OnCooldown_WalksInstead(t *testing.T) {
	// Arrange
	w, alpha := newEliteWorld(t, testCharge)
	w.addThreat(alpha, "p1", 1)
	w.Tick(0.05) // charges
	w.players["p1"].Pos = Vec2{15.5, 1.5}
	w.players["p1"].effects = nil
	start := alpha.Pos.X

	// Act
	w.Tick(0.05)

	// Assert: moved one normal step, no second dash
	assertNear(t, "alpha x", alpha.Pos.X, start+MonsterSpeed*0.05)
}

func TestHowl_PullsIdleMonstersNearby(t *testing.T) {
	// Arrange: one wolf within 6 tiles of the alpha, one beyond
	w, alpha := newEliteWorld(t, testHowl)
	near := w.SpawnMonster("wolf", "Wolf", Vec2{11.5, 1.5}, 50)
	far := w.SpawnMonster("wolf", "Wolf", Vec2{19.5, 1.5}, 50)
	w.addThreat(alpha, "p1", 1)

	// Act
	w.Tick(0.05)

	// Assert
	if m := w.monsters[near]; m.ai != aiChasing || m.target != "p1" {
		t.Errorf("near wolf ai = %d target = %q, want chasing p1", m.ai, m.target)
	}
	if m := w.monsters[far]; m.ai != aiIdle {
		t.Errorf("far wolf ai = %d, want idle", m.ai)
	}
	events := w.DrainEvents()
	if used, ok := events[0].(MonsterAbilityUsed); !ok || used.Kind != MonsterHowl {
		t.Errorf("events[0] = %+v, want a howl", events[0])
	}
}

func TestEvade_ResetsAbilityCooldowns(t *testing.T) {
	// Arrange
	w, alpha := newEliteWorld(t, testHowl)
	w.addThreat(alpha, "p1", 1)
	w.Tick(0.05) // howls

	// Act
	w.evade(alpha)

	// Assert
	if len(alpha.abilityReadyAt) != 0 {
		t.Errorf("cooldowns = %v, want reset", alpha.abilityReadyAt)
	}
}

func TestSnapshot_MarksElites(t *testing.T) {
	// Arrange
	w, _ := newEliteWorld(t)

	// Act
	s := w.Snapshot()

	// Assert
	if !s.Monsters[0].Elite {
		t.Error("alpha wolf should be marked elite")
	}
}
