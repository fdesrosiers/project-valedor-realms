package world

import (
	"reflect"
	"slices"
	"testing"
)

// newCharacterWorld knows a sword, an armor, and a quest with two objectives.
func newCharacterWorld(t *testing.T) *World {
	t.Helper()
	w := newTestWorld(t,
		"############",
		"#..........#",
		"############")
	warrior := testWarrior
	warrior.StartingItems = []string{"sword"}
	w.AddClass(warrior)
	w.AddItem(Item{ID: "sword", Name: "Sword", Slot: SlotWeapon, Attack: 5})
	w.AddItem(Item{ID: "vest", Name: "Vest", Slot: SlotArmor, BonusHP: 30})
	w.AddQuest(Quest{ID: "cull", Name: "Cull", Objectives: []Objective{
		{Kind: ObjectiveKill, Target: "wolf", Count: 5},
		{Kind: ObjectiveKill, Target: "bear", Count: 2},
	}})
	return w
}

func savedPapa() Character {
	return Character{
		Name: "Papa", Class: "warrior", XP: 260, Pos: Vec2{6.5, 1.5}, HP: 42, Mana: 7,
		Bag:        []string{"sword", "sword"},
		Equipment:  map[ItemSlot]string{SlotArmor: "vest"},
		Quests:     map[string][]int{"cull": {3, 1}},
		QuestsDone: []string{"intro"},
	}
}

func TestRestoreThenExport_GivesTheSameCharacter(t *testing.T) {
	// Arrange
	w := newCharacterWorld(t)
	want := savedPapa()

	// Act
	dropped, err := w.Restore("p1", "Papa", "warrior", want)
	got, _ := w.ExportCharacter("p1")

	// Assert
	if err != nil || len(dropped) != 0 {
		t.Fatalf("dropped = %v, err = %v", dropped, err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestRestore_DerivesLevelAndMaxHP_WithoutEvents(t *testing.T) {
	// Arrange
	w := newCharacterWorld(t)

	// Act
	w.Restore("p1", "Papa", "warrior", savedPapa())

	// Assert: 260 XP is level 3, and the vest gives 30 HP
	p, _ := w.Player("p1")
	if p.Level != 3 {
		t.Errorf("level = %d, want 3", p.Level)
	}
	if want := testWarrior.maxHP(3) + 30; p.MaxHP != want {
		t.Errorf("max hp = %d, want %d", p.MaxHP, want)
	}
	if events := w.DrainEvents(); len(events) != 0 {
		t.Errorf("events = %+v, want none", events)
	}
}

func TestRestore_ContentChanged_DropsUnknownAndKeepsTheRest(t *testing.T) {
	// Arrange: a deleted item and quest, an objective added to "cull" since
	// the save, and a position that is now inside a wall
	w := newCharacterWorld(t)
	c := savedPapa()
	c.Bag = []string{"old_axe", "sword"}
	c.Equipment[SlotTrinket] = "old_ring"
	c.Quests = map[string][]int{"cull": {3}, "old_quest": {1}}
	c.Pos = Vec2{0.5, 0.5}

	// Act
	dropped, err := w.Restore("p1", "Papa", "warrior", c)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"old_axe", "old_ring", "old_quest"}; !slices.Equal(dropped, want) {
		t.Errorf("dropped = %v, want %v", dropped, want)
	}
	p := w.players["p1"]
	if !slices.Equal(p.bag, []string{"sword"}) || !slices.Equal(p.quests["cull"], []int{3, 0}) {
		t.Errorf("bag = %v, cull = %v", p.bag, p.quests["cull"])
	}
	if p.Pos != w.spawn {
		t.Errorf("pos = %v, want the spawn point", p.Pos)
	}
}

func TestExportCharacter_IsIndependentFromThePlayer(t *testing.T) {
	// Arrange
	w := newCharacterWorld(t)
	w.Restore("p1", "Papa", "warrior", savedPapa())
	c, _ := w.ExportCharacter("p1")

	// Act: the player keeps playing after the export
	p := w.players["p1"]
	w.creditKill(p, "wolf")
	p.bag[0] = "vest"
	p.equipment[SlotWeapon] = "sword"

	// Assert
	if !reflect.DeepEqual(c, savedPapa()) {
		t.Errorf("the exported copy changed: %+v", c)
	}
}

func TestRestore_PositionWalledInSinceTheSave_StartsAtSpawn(t *testing.T) {
	// Arrange: free ground, but no way to walk there
	w := newTestWorld(t,
		"############",
		"#....#.....#",
		"############")
	c := Character{Pos: Vec2{8.5, 1.5}, HP: 10}

	// Act
	_, err := w.Restore("p1", "Papa", "", c)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if p := w.players["p1"]; p.Pos != w.spawn {
		t.Errorf("pos = %v, want the spawn point %v", p.Pos, w.spawn)
	}
}
