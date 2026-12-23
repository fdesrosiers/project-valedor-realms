package world

import "testing"

// newBossWorld returns a boss with 1000 HP, chasing p1, and two phases.
func newBossWorld(t *testing.T) (*World, *Monster) {
	t.Helper()
	w := newTestWorld(t,
		"######################",
		"#....................#",
		"######################")
	w.Join("p1", "Papa")
	id := w.Spawn(MonsterStats{
		Kind: "boss", Name: "Boss", MaxHP: 1000, Speed: 4, BiteDamage: 10, BiteRange: 1.2,
		BiteCooldown: 2, LeashRadius: 20, RespawnDelay: 10, Boss: true,
		Abilities: []MonsterAbility{testHowl},
		Phases: []MonsterPhase{
			{Name: "Angry", BelowHP: 0.6, BiteCooldown: 1.5},
			{Name: "Enraged", BelowHP: 0.3, BiteDamage: 25, Abilities: []MonsterAbility{testSlam}},
		},
	}, Vec2{7.5, 1.5})
	w.addThreat(w.monsters[id], "p1", 1)
	return w, w.monsters[id]
}

func TestPhase_ChangesOnlyBelowThreshold(t *testing.T) {
	// Arrange
	w, boss := newBossWorld(t)

	// Act + Assert: exactly 60% is not below 60%
	w.hitMonster(w.players["p1"], boss, 400)
	if boss.phaseName() != "" {
		t.Errorf("at 60%%: phase = %q, want none", boss.phaseName())
	}

	// Act + Assert: only the stats named by the phase change
	w.hitMonster(w.players["p1"], boss, 1)
	if boss.phaseName() != "Angry" || boss.stats.BiteCooldown != 1.5 {
		t.Errorf("phase = %q, bite cooldown = %v, want Angry, 1.5", boss.phaseName(), boss.stats.BiteCooldown)
	}
	if boss.stats.BiteDamage != 10 || boss.stats.Abilities[0].ID != "howl" {
		t.Errorf("stats the phase does not mention changed: %+v", boss.stats)
	}
}

func TestPhase_BigHit_SkipsToTheLastOne(t *testing.T) {
	// Arrange
	w, boss := newBossWorld(t)

	// Act
	w.hitMonster(w.players["p1"], boss, 900)

	// Assert: phases replace the NORMAL stats, they do not add up
	if boss.phaseName() != "Enraged" || boss.stats.BiteDamage != 25 || boss.stats.Abilities[0].ID != "slam" {
		t.Errorf("phase = %q, stats = %+v", boss.phaseName(), boss.stats)
	}
	if boss.stats.BiteCooldown != 2 {
		t.Errorf("bite cooldown = %v, want the normal 2", boss.stats.BiteCooldown)
	}
}

func TestPhase_ResetsWhenTheFightIsOver(t *testing.T) {
	cases := map[string]func(w *World, m *Monster){
		"goes home": func(w *World, m *Monster) { w.evade(m) },
		"killed":    func(w *World, m *Monster) { w.hitMonster(w.players["p1"], m, m.HP) },
	}
	for name, end := range cases {
		t.Run(name, func(t *testing.T) {
			// Arrange
			w, boss := newBossWorld(t)
			w.hitMonster(w.players["p1"], boss, 900)

			// Act: long enough to walk home, or to respawn
			end(w, boss)
			w.Tick(11)
			w.Tick(0.05)

			// Assert
			if boss.dead || boss.HP != 1000 || boss.phaseName() != "" || boss.stats.BiteDamage != 10 {
				t.Errorf("dead = %v, hp = %d, phase = %q, bite = %d", boss.dead, boss.HP, boss.phaseName(), boss.stats.BiteDamage)
			}
		})
	}
}

func TestSnapshot_ShowsBossAndPhase(t *testing.T) {
	// Arrange
	w, boss := newBossWorld(t)
	w.hitMonster(w.players["p1"], boss, 900)

	// Act
	s := w.Snapshot().Monsters[0]

	// Assert
	if !s.Boss || s.Phase != "Enraged" {
		t.Errorf("boss = %v, phase = %q", s.Boss, s.Phase)
	}
}

// newRandomSlamWorld returns an alpha whose slam picks a random player.
func newRandomSlamWorld(t *testing.T) (*World, *Monster) {
	t.Helper()
	slam := testSlam
	slam.Target = TargetRandom
	slam.Range = 10
	w, alpha := newEliteWorld(t, slam)
	w.Join("p2", "Fiston")
	w.Join("p3", "Maman")
	for id, x := range map[EntityID]float64{"p1": 6.5, "p2": 3.5, "p3": 11.5} {
		w.players[id].Pos = Vec2{x, 1.5}
	}
	w.addThreat(alpha, "p1", 100) // p1 is the tank
	return w, alpha
}

func TestRandomSlam_AimsAtTheOthersNotTheTank(t *testing.T) {
	// Arrange
	w, alpha := newRandomSlamWorld(t)
	w.addThreat(alpha, "p2", 1)
	w.addThreat(alpha, "p3", 1)
	seen := map[float64]int{}

	// Act: many slams, each one abandoned to start again
	for range 200 {
		w.Tick(0.05)
		seen[alpha.cast.center.X]++
		alpha.cast = nil
		clear(alpha.abilityReadyAt)
	}

	// Assert: both of them, never the tank
	if seen[3.5] == 0 || seen[11.5] == 0 || len(seen) != 2 {
		t.Errorf("zones by x = %v, want only 3.5 and 11.5", seen)
	}
}

func TestRandomSlam_IgnoresPlayersOutsideTheFight(t *testing.T) {
	// Arrange: p2 and p3 are close but did nothing to the alpha
	w, alpha := newRandomSlamWorld(t)

	// Act
	w.Tick(0.05)

	// Assert: alone in the fight, the tank is the only choice
	if alpha.cast == nil || alpha.cast.center.X != 6.5 {
		t.Errorf("cast = %+v, want it on p1", alpha.cast)
	}
}

func TestRandomSlam_SkipsPlayersItCannotAimAt(t *testing.T) {
	// Arrange: p2 is too far, p3 is stunned
	w, alpha := newRandomSlamWorld(t)
	w.addThreat(alpha, "p2", 1)
	w.addThreat(alpha, "p3", 1)
	w.players["p2"].Pos = Vec2{19.5, 1.5}
	w.applyEffect(&w.players["p3"].Entity, "stun", EffectSpec{Kind: EffectStun, Duration: 5}, alpha.ID)

	// Act
	w.Tick(0.05)

	// Assert
	if alpha.cast == nil || alpha.cast.center.X != 6.5 {
		t.Errorf("cast = %+v, want it on p1", alpha.cast)
	}
}
