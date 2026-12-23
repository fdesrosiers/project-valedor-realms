package world

import (
	"errors"
	"testing"
)

var (
	testFrostSlow  = EffectSpec{Kind: EffectSlow, Duration: 4, Magnitude: 0.5}
	testBurn       = EffectSpec{Kind: EffectDoT, Duration: 3, Magnitude: 4}
	testShieldWall = Ability{
		ID: "shield_wall", Name: "Shield Wall", Kind: AbilityBuff, ManaCost: 10, Cooldown: 20,
		Effect: &EffectSpec{Kind: EffectShield, Duration: 6, Magnitude: 0.5},
	}
)

// newEffectWorld: a mage with slowing Frost Nova and burning Fireball, a
// warrior with Shield Wall, both at (1.5, 1.5) in a corridor.
func newEffectWorld(t *testing.T) *World {
	t.Helper()
	w := newTestWorld(t,
		"####################",
		"#..................#",
		"####################")
	mage := testMage
	nova, fire := testFrostNova, testFireball
	nova.Effect, fire.Effect = &testFrostSlow, &testBurn
	mage.Abilities = []Ability{fire, nova}
	w.AddClass(mage)
	warrior := testWarrior
	warrior.Abilities = []Ability{testShieldWall}
	w.AddClass(warrior)
	return w
}

func TestCast_FrostNova_SlowsMonstersHit(t *testing.T) {
	// Arrange
	w := newEffectWorld(t)
	w.JoinAs("p1", "Papa", "mage")
	wolf := w.SpawnMonster("wolf", "Wolf", Vec2{3.5, 1.5}, 200)

	// Act
	w.Cast("p1", "frost_nova", "")

	// Assert
	m := w.monsters[wolf]
	assertNear(t, "speed factor", m.speedFactor(), 0.5)
	if s := w.Snapshot().Monsters[0].Effects; len(s) != 1 || s[0].Kind != EffectSlow {
		t.Errorf("snapshot effects = %+v, want one slow", s)
	}
}

func TestSlow_MonsterChasesAtReducedSpeed(t *testing.T) {
	// Arrange: two identical wolves chasing Papa, only one slowed
	w := newEffectWorld(t)
	w.JoinAs("p1", "Papa", "mage")
	fast := w.SpawnMonster("wolf", "Wolf", Vec2{10.5, 1.5}, 200)
	slow := w.SpawnMonster("wolf", "Wolf", Vec2{10.5, 1.5}, 200)
	w.addThreat(w.monsters[fast], "p1", 1)
	w.addThreat(w.monsters[slow], "p1", 1)
	w.applyEffect(&w.monsters[slow].Entity, "frost_nova", testFrostSlow, "p1")

	// Act
	w.Tick(0.5)

	// Assert: fast moved 2 tiles (4 t/s), slow only 1
	assertNear(t, "fast x", w.monsters[fast].Pos.X, 8.5)
	assertNear(t, "slow x", w.monsters[slow].Pos.X, 9.5)
}

func TestEffect_ExpiresAfterDuration(t *testing.T) {
	// Arrange
	w := newEffectWorld(t)
	w.JoinAs("p1", "Papa", "mage")
	wolf := w.SpawnMonster("wolf", "Wolf", Vec2{15.5, 1.5}, 200)
	w.applyEffect(&w.monsters[wolf].Entity, "frost_nova", testFrostSlow, "p1")

	// Act
	w.Tick(4.0)

	// Assert
	if fx := w.monsters[wolf].effects; len(fx) != 0 {
		t.Errorf("effects = %+v, want none after 4s", fx)
	}
}

func TestEffect_ReapplySameID_RefreshesInsteadOfStacking(t *testing.T) {
	// Arrange
	w := newEffectWorld(t)
	w.JoinAs("p1", "Papa", "mage")
	wolf := w.SpawnMonster("wolf", "Wolf", Vec2{15.5, 1.5}, 200)
	m := w.monsters[wolf]
	w.applyEffect(&m.Entity, "frost_nova", testFrostSlow, "p1")
	w.Tick(3.0)

	// Act
	w.applyEffect(&m.Entity, "frost_nova", testFrostSlow, "p1")

	// Assert
	if len(m.effects) != 1 {
		t.Fatalf("got %d effects, want 1", len(m.effects))
	}
	assertNear(t, "remaining", m.effectStates(w.now)[0].Remaining, 4.0)
}

func TestDoT_DealsDamageEachIntervalAndGivesThreat(t *testing.T) {
	// Arrange: fireball (28) + burn of 4/s for 3s
	w := newEffectWorld(t)
	w.JoinAs("p1", "Papa", "mage")
	wolf := w.SpawnMonster("wolf", "Wolf", Vec2{6.5, 1.5}, 200)
	w.Cast("p1", "fireball", wolf)
	w.monsters[wolf].stats.Speed = 0.0001 // keep it far away: no bites, no leash

	// Act
	w.Tick(1.0)
	w.Tick(1.0)
	w.Tick(1.0)
	w.Tick(1.0) // expired: no 4th tick

	// Assert
	if hp := w.monsters[wolf].HP; hp != 200-28-3*4 {
		t.Errorf("wolf hp = %d, want %d", hp, 200-28-3*4)
	}
	assertNear(t, "threat", w.Threat(wolf, "p1"), 28+3*4)
}

func TestDoT_KillingTick_RewardsCaster(t *testing.T) {
	// Arrange: wolf with exactly fireball + one burn tick of HP
	w := newEffectWorld(t)
	w.JoinAs("p1", "Papa", "mage")
	wolf := w.SpawnMonster("wolf", "Wolf", Vec2{6.5, 1.5}, 28+4)
	w.Cast("p1", "fireball", wolf)

	// Act
	w.Tick(1.0)

	// Assert
	if !w.monsters[wolf].dead {
		t.Fatal("wolf should be dead")
	}
	if p, _ := w.Player("p1"); p.XP != KillXP {
		t.Errorf("xp = %d, want %d", p.XP, KillXP)
	}
}

func TestShieldWall_HalvesIncomingDamage(t *testing.T) {
	// Arrange
	w := newEffectWorld(t)
	w.JoinAs("p1", "Papa", "warrior")
	w.Cast("p1", "shield_wall", "")
	p := w.players["p1"]
	before := p.HP

	// Act
	w.damagePlayer("m1", p, 20)

	// Assert
	if p.HP != before-10 {
		t.Errorf("hp = %d, want %d (half of 20 absorbed)", p.HP, before-10)
	}
}

func TestMitigate_AlwaysAtLeastOneDamage(t *testing.T) {
	// Arrange
	e := &Entity{effects: []activeEffect{{EffectSpec: EffectSpec{Kind: EffectShield, Magnitude: 1}}}}

	// Act / Assert
	if got := e.mitigate(5); got != 1 {
		t.Errorf("mitigate(5) under a 100%% shield = %d, want 1", got)
	}
}

func TestStun_PlayerCannotMoveAttackOrCast(t *testing.T) {
	// Arrange
	w := newEffectWorld(t)
	w.JoinAs("p1", "Papa", "mage")
	wolf := w.SpawnMonster("wolf", "Wolf", Vec2{2.5, 1.5}, 200)
	w.applyEffect(&w.players["p1"].Entity, "charge", EffectSpec{Kind: EffectStun, Duration: 1}, wolf)
	w.QueueInput("p1", 1, Vec2{X: 1})

	// Act
	errAttack := w.Attack("p1", wolf)
	errCast := w.Cast("p1", "fireball", wolf)
	w.players["p1"].Pos = Vec2{1.5, 1.5}
	w.Tick(0.5)

	// Assert
	if !errors.Is(errAttack, ErrStunned) || !errors.Is(errCast, ErrStunned) {
		t.Errorf("attack err = %v, cast err = %v, want ErrStunned", errAttack, errCast)
	}
	assertNear(t, "x", w.players["p1"].Pos.X, 1.5)
}

func TestDeath_ClearsEffects(t *testing.T) {
	// Arrange
	w := newEffectWorld(t)
	w.JoinAs("p1", "Papa", "mage")
	p := w.players["p1"]
	w.applyEffect(&p.Entity, "poison", EffectSpec{Kind: EffectDoT, Duration: 10, Magnitude: 1}, "m1")

	// Act
	w.damagePlayer("m1", p, p.HP)

	// Assert
	if len(p.effects) != 0 {
		t.Errorf("effects = %+v, want none after death", p.effects)
	}
}
