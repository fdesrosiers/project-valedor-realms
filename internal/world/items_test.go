package world

import (
	"errors"
	"testing"
)

var (
	testSword  = Item{ID: "rusty_sword", Name: "Rusty Sword", Slot: SlotWeapon, Attack: 3}
	testAxe    = Item{ID: "axe", Name: "Axe", Slot: SlotWeapon, Attack: 6}
	testVest   = Item{ID: "hide_vest", Name: "Hide Vest", Slot: SlotArmor, BonusHP: 15}
	testPotion = Item{ID: "potion", Name: "Healing Potion", Slot: SlotConsumable, Heal: 40}
)

func newItemWorld(t *testing.T) *World {
	t.Helper()
	w := newTestWorld(t,
		"##########",
		"#........#",
		"##########")
	for _, it := range []Item{testSword, testAxe, testVest, testPotion} {
		w.AddItem(it)
	}
	w.Join("p1", "Papa")
	return w
}

func spawnLootWolf(w *World, pos Vec2, loot ...LootEntry) EntityID {
	return w.Spawn(MonsterStats{
		Kind: "wolf", Name: "Wolf", MaxHP: AttackDamage, Speed: MonsterSpeed,
		BiteRange: BiteRange, LeashRadius: LeashRadius, XP: KillXP,
		RespawnDelay: MonsterRespawnDelay, Loot: loot,
	}, pos)
}

func TestKill_GuaranteedLoot_DropsOnTheGround(t *testing.T) {
	// Arrange
	w := newItemWorld(t)
	wolf := spawnLootWolf(w, Vec2{2.5, 1.5}, LootEntry{Item: "rusty_sword", Chance: 1})

	// Act
	w.Attack("p1", wolf)

	// Assert
	loot := w.Snapshot().Loot
	if len(loot) != 1 || loot[0].Item != "rusty_sword" || loot[0].Name != "Rusty Sword" {
		t.Errorf("loot = %+v, want one Rusty Sword", loot)
	}
}

func TestKill_ZeroChanceLoot_NeverDrops(t *testing.T) {
	// Arrange
	w := newItemWorld(t)
	wolf := spawnLootWolf(w, Vec2{2.5, 1.5}, LootEntry{Item: "rusty_sword", Chance: 0})

	// Act
	w.Attack("p1", wolf)

	// Assert
	if loot := w.Snapshot().Loot; len(loot) != 0 {
		t.Errorf("loot = %+v, want none", loot)
	}
}

func TestLoot_SameSeed_SameDrops(t *testing.T) {
	// Arrange: two worlds, same seed, 50% drops
	drops := func() int {
		w := newItemWorld(t)
		w.Seed(42)
		for range 20 {
			wolf := spawnLootWolf(w, Vec2{2.5, 1.5}, LootEntry{Item: "potion", Chance: 0.5})
			w.players["p1"].nextAttackAt = 0 // skip the attack cooldown
			w.Attack("p1", wolf)
		}
		return len(w.loot)
	}

	// Act
	a, b := drops(), drops()

	// Assert
	if a != b {
		t.Errorf("drops = %d then %d, want identical with the same seed", a, b)
	}
}

func TestPickUp_InRange_MovesItemToBag(t *testing.T) {
	// Arrange
	w := newItemWorld(t)
	wolf := spawnLootWolf(w, Vec2{2.5, 1.5}, LootEntry{Item: "potion", Chance: 1})
	w.Attack("p1", wolf)
	lootID := w.Snapshot().Loot[0].ID
	w.DrainEvents()

	// Act
	err := w.PickUp("p1", lootID)

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	bag, _, _ := w.Inventory("p1")
	if len(bag) != 1 || bag[0].ID != "potion" {
		t.Errorf("bag = %+v, want [potion]", bag)
	}
	if len(w.Snapshot().Loot) != 0 {
		t.Error("loot still on the ground")
	}
	events := w.DrainEvents()
	if _, ok := events[0].(ItemLooted); !ok {
		t.Errorf("events = %+v, want ItemLooted first", events)
	}
}

func TestPickUp_OutOfRange_Fails(t *testing.T) {
	// Arrange
	w := newItemWorld(t)
	wolf := spawnLootWolf(w, Vec2{2.5, 1.5}, LootEntry{Item: "potion", Chance: 1})
	w.Attack("p1", wolf)
	w.players["p1"].Pos = Vec2{7.5, 1.5}

	// Act
	err := w.PickUp("p1", w.Snapshot().Loot[0].ID)

	// Assert
	if !errors.Is(err, ErrOutOfRange) {
		t.Errorf("err = %v, want ErrOutOfRange", err)
	}
}

func TestPickUp_BagFull_Fails(t *testing.T) {
	// Arrange
	w := newItemWorld(t)
	for range BagSize {
		w.GiveItem("p1", "potion")
	}
	wolf := spawnLootWolf(w, Vec2{2.5, 1.5}, LootEntry{Item: "potion", Chance: 1})
	w.Attack("p1", wolf)

	// Act
	err := w.PickUp("p1", w.Snapshot().Loot[0].ID)

	// Assert
	if !errors.Is(err, ErrBagFull) {
		t.Errorf("err = %v, want ErrBagFull", err)
	}
}

func TestLoot_DespawnsAfterDelay(t *testing.T) {
	// Arrange
	w := newItemWorld(t)
	wolf := spawnLootWolf(w, Vec2{2.5, 1.5}, LootEntry{Item: "potion", Chance: 1})
	w.Attack("p1", wolf)

	// Act
	w.Tick(LootDespawn)

	// Assert
	if loot := w.Snapshot().Loot; len(loot) != 0 {
		t.Errorf("loot = %+v, want despawned", loot)
	}
}

func TestUseItem_EquipWeapon_IncreasesAttackDamage(t *testing.T) {
	// Arrange
	w := newItemWorld(t)
	w.GiveItem("p1", "rusty_sword")
	wolf := w.SpawnMonster("wolf", "Wolf", Vec2{2.5, 1.5}, 100)

	// Act
	w.UseItem("p1", 0)
	w.Attack("p1", wolf)

	// Assert
	if hp := w.monsters[wolf].HP; hp != 100-AttackDamage-3 {
		t.Errorf("wolf hp = %d, want %d", hp, 100-AttackDamage-3)
	}
	bag, eq, _ := w.Inventory("p1")
	if len(bag) != 0 || eq[SlotWeapon].ID != "rusty_sword" {
		t.Errorf("bag = %+v, equipped = %+v", bag, eq)
	}
}

func TestUseItem_EquipOverExisting_SwapsIntoBag(t *testing.T) {
	// Arrange
	w := newItemWorld(t)
	w.GiveItem("p1", "rusty_sword")
	w.GiveItem("p1", "axe")
	w.UseItem("p1", 0) // sword equipped, bag = [axe]

	// Act
	w.UseItem("p1", 0) // equip the axe

	// Assert
	bag, eq, _ := w.Inventory("p1")
	if eq[SlotWeapon].ID != "axe" || len(bag) != 1 || bag[0].ID != "rusty_sword" {
		t.Errorf("bag = %+v, equipped = %+v, want axe equipped and sword in bag", bag, eq)
	}
}

func TestUseItem_EquipArmor_RaisesMaxHP_UnequipLowersIt(t *testing.T) {
	// Arrange
	w := newItemWorld(t)
	w.GiveItem("p1", "hide_vest")

	// Act
	w.UseItem("p1", 0)
	equipped, _ := w.Player("p1")
	w.Unequip("p1", SlotArmor)
	unequipped, _ := w.Player("p1")

	// Assert
	if equipped.MaxHP != PlayerMaxHP+15 {
		t.Errorf("max hp with vest = %d, want %d", equipped.MaxHP, PlayerMaxHP+15)
	}
	if unequipped.MaxHP != PlayerMaxHP || unequipped.HP > unequipped.MaxHP {
		t.Errorf("after unequip: hp %d / %d, want max %d", unequipped.HP, unequipped.MaxHP, PlayerMaxHP)
	}
}

func TestUseItem_LevelUp_KeepsGearBonus(t *testing.T) {
	// Arrange
	w := newItemWorld(t)
	w.GiveItem("p1", "hide_vest")
	w.UseItem("p1", 0)

	// Act
	w.gainXP(w.players["p1"], 100) // level 2

	// Assert
	if p, _ := w.Player("p1"); p.MaxHP != PlayerMaxHP+HPPerLevel+15 {
		t.Errorf("max hp = %d, want %d", p.MaxHP, PlayerMaxHP+HPPerLevel+15)
	}
}

func TestUseItem_Potion_HealsAndIsConsumed(t *testing.T) {
	// Arrange
	w := newItemWorld(t)
	w.GiveItem("p1", "potion")
	w.players["p1"].HP = 20

	// Act
	err := w.UseItem("p1", 0)

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	p, _ := w.Player("p1")
	bag, _, _ := w.Inventory("p1")
	if p.HP != 60 || len(bag) != 0 {
		t.Errorf("hp = %d, bag = %+v, want 60 and empty", p.HP, bag)
	}
}

func TestUseItem_HealingPotionAtFullHealth_Refused(t *testing.T) {
	// Arrange
	w := newItemWorld(t)
	w.GiveItem("p1", "potion")

	// Act
	err := w.UseItem("p1", 0)

	// Assert
	bag, _, _ := w.Inventory("p1")
	if !errors.Is(err, ErrFullHealth) || len(bag) != 1 {
		t.Errorf("err = %v, bag = %d items, want ErrFullHealth and potion kept", err, len(bag))
	}
}

func TestJoin_StartingItems_InBag(t *testing.T) {
	// Arrange
	w := newItemWorld(t)
	c := testMage
	c.StartingItems = []string{"potion", "potion"}
	w.AddClass(c)

	// Act
	w.JoinAs("p2", "Fiston", "mage")

	// Assert
	if bag, _, _ := w.Inventory("p2"); len(bag) != 2 {
		t.Errorf("bag = %+v, want 2 potions", bag)
	}
}
