package world

import "testing"

func TestSpawn_MonsterBitesWithItsOwnDamage(t *testing.T) {
	// Arrange
	w, _ := newAIWorld(t, Vec2{10.5, 1.5})
	stats := MonsterStats{
		Kind: "alpha_wolf", Name: "Alpha Wolf", MaxHP: 100,
		Speed: 4, BiteDamage: 20, BiteRange: 1.2, BiteCooldown: 2,
		LeashRadius: 8, XP: 60, RespawnDelay: 30,
	}
	alpha := w.Spawn(stats, Vec2{2.5, 1.5})
	w.Attack("p1", alpha)

	// Act
	w.Tick(0.05)

	// Assert
	if hp := playerHP(t, w); hp != PlayerMaxHP-20 {
		t.Errorf("player hp = %d, want %d", hp, PlayerMaxHP-20)
	}
}

func TestSpawn_KillGivesTheMonstersXP(t *testing.T) {
	// Arrange
	w, _ := newAIWorld(t, Vec2{10.5, 1.5})
	stats := MonsterStats{
		Kind: "rabbit", Name: "Rabbit", MaxHP: AttackDamage,
		Speed: 1, BiteRange: 1, BiteCooldown: 1, LeashRadius: 5,
		XP: 3, RespawnDelay: 5,
	}
	rabbit := w.Spawn(stats, Vec2{2.5, 1.5})

	// Act
	w.Attack("p1", rabbit)

	// Assert
	if p, _ := w.Player("p1"); p.XP != 3 {
		t.Errorf("xp = %d, want 3", p.XP)
	}
}
