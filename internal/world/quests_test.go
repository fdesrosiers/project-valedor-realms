package world

import (
	"errors"
	"slices"
	"testing"
)

var (
	testPelt = Item{ID: "wolf_pelt", Name: "Wolf Pelt", Slot: SlotQuest}

	// A little chain: cull -> pelts. alpha is gated by level only.
	testCull = Quest{
		ID: "cull", Name: "Thinning the Pack", Giver: "elder",
		Objectives:  []Objective{{Kind: ObjectiveKill, Target: "wolf", Name: "Wolf", Count: 2}},
		RewardXP:    50,
		RewardItems: []string{"potion"},
	}
	testPelts = Quest{
		ID: "pelts", Name: "Pelts for the Winter", Giver: "elder", Requires: "cull",
		Objectives: []Objective{{Kind: ObjectiveCollect, Target: "wolf_pelt", Name: "Wolf Pelt", Count: 2}},
		RewardXP:   30,
	}
	testAlpha = Quest{
		ID: "alpha", Name: "Leader of the Pack", Giver: "elder", MinLevel: 3,
		Objectives: []Objective{{Kind: ObjectiveKill, Target: "alpha_wolf", Name: "Alpha Wolf", Count: 1}},
		RewardXP:   100,
	}
)

// newQuestWorld: a long corridor, the Elder one tile right of spawn, and p1
// at spawn (within QuestRange of the Elder).
func newQuestWorld(t *testing.T) *World {
	t.Helper()
	w := newTestWorld(t,
		"########################################",
		"#......................................#",
		"########################################")
	w.AddItem(testPelt)
	w.AddItem(testPotion)
	w.AddNPC(NPC{ID: "elder", Name: "Elder", Pos: Vec2{2.5, 1.5}})
	for _, q := range []Quest{testCull, testPelts, testAlpha} {
		w.AddQuest(q)
	}
	w.Join("p1", "Papa")
	return w
}

// killMonsters makes a player one-shot n fresh monsters of a kind.
func killMonsters(t *testing.T, w *World, player EntityID, kind string, n int) {
	t.Helper()
	p := w.players[player]
	for range n {
		m := w.SpawnMonster(kind, kind, p.Pos.Add(Vec2{X: 1}), 1)
		if err := w.Attack(player, m); err != nil {
			t.Fatalf("attack: %v", err)
		}
		w.Tick(AttackCooldown) // ready for the next swing
	}
}

// logEntry returns a quest as shown in the player's quest log, ok=false when
// it isn't shown (locked or done).
func logEntry(w *World, player EntityID, questID string) (QuestState, bool) {
	log, _ := w.QuestLog(player)
	for _, q := range log {
		if q.ID == questID {
			return q, true
		}
	}
	return QuestState{}, false
}

// finishCull accepts, completes and turns in the first quest of the chain.
func finishCull(t *testing.T, w *World, player EntityID) {
	t.Helper()
	if err := w.AcceptQuest(player, "cull"); err != nil {
		t.Fatalf("accept cull: %v", err)
	}
	killMonsters(t, w, player, "wolf", 2)
	if err := w.CompleteQuest(player, "cull"); err != nil {
		t.Fatalf("complete cull: %v", err)
	}
	w.DrainEvents()
}

func TestQuestLog_NewPlayer_SeesOnlyAvailableQuests(t *testing.T) {
	// Arrange
	w := newQuestWorld(t)

	// Act
	log, ok := w.QuestLog("p1")

	// Assert: pelts needs cull first, alpha needs level 3
	if !ok || len(log) != 1 || log[0].ID != "cull" || log[0].Status != QuestAvailable {
		t.Fatalf("log = %+v, want only cull, available", log)
	}
	if len(log[0].RewardItems) != 1 || log[0].RewardItems[0].Name != "Healing Potion" {
		t.Errorf("rewards = %+v, want the potion", log[0].RewardItems)
	}
}

func TestAcceptQuest_NearGiver_BecomesActive(t *testing.T) {
	// Arrange
	w := newQuestWorld(t)

	// Act
	err := w.AcceptQuest("p1", "cull")

	// Assert
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	if q, _ := logEntry(w, "p1", "cull"); q.Status != QuestActive || q.Objectives[0].Progress != 0 {
		t.Errorf("cull = %+v, want active with 0 progress", q)
	}
	if !slices.Contains(w.DrainEvents(), any(QuestsChanged{Player: "p1"})) {
		t.Error("want a QuestsChanged event")
	}
}

func TestAcceptQuest_Refused(t *testing.T) {
	cases := []struct {
		name    string
		arrange func(w *World)
		quest   string
		want    error
	}{
		{"far from the giver", func(w *World) { w.players["p1"].Pos = Vec2{20.5, 1.5} }, "cull", ErrOutOfRange},
		{"prerequisite not done", func(w *World) {}, "pelts", ErrQuestUnavailable},
		{"level too low", func(w *World) {}, "alpha", ErrQuestUnavailable},
		{"unknown quest", func(w *World) {}, "dragon", ErrQuestUnavailable},
		{"already accepted", func(w *World) { w.AcceptQuest("p1", "cull") }, "cull", ErrQuestUnavailable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			w := newQuestWorld(t)
			tc.arrange(w)

			// Act
			err := w.AcceptQuest("p1", tc.quest)

			// Assert
			if !errors.Is(err, tc.want) {
				t.Errorf("err = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestKillQuest_MatchingKills_CountUpToReady(t *testing.T) {
	// Arrange
	w := newQuestWorld(t)
	w.AcceptQuest("p1", "cull")

	// Act + Assert: one kill, then two more (the count stops at 2)
	killMonsters(t, w, "p1", "wolf", 1)
	if q, _ := logEntry(w, "p1", "cull"); q.Status != QuestActive || q.Objectives[0].Progress != 1 {
		t.Errorf("after 1 kill: %+v, want active 1/2", q)
	}
	killMonsters(t, w, "p1", "wolf", 2)
	if q, _ := logEntry(w, "p1", "cull"); q.Status != QuestReady || q.Objectives[0].Progress != 2 {
		t.Errorf("after 3 kills: %+v, want ready 2/2", q)
	}
}

func TestKillQuest_OtherMonsterKind_DoesNotCount(t *testing.T) {
	// Arrange
	w := newQuestWorld(t)
	w.AcceptQuest("p1", "cull")

	// Act
	killMonsters(t, w, "p1", "boar", 2)

	// Assert
	if q, _ := logEntry(w, "p1", "cull"); q.Objectives[0].Progress != 0 {
		t.Errorf("progress = %d, want 0", q.Objectives[0].Progress)
	}
}

func TestKillQuest_KillBeforeAccepting_DoesNotCount(t *testing.T) {
	// Arrange
	w := newQuestWorld(t)
	killMonsters(t, w, "p1", "wolf", 2)

	// Act
	w.AcceptQuest("p1", "cull")

	// Assert
	if q, _ := logEntry(w, "p1", "cull"); q.Objectives[0].Progress != 0 {
		t.Errorf("progress = %d, want 0", q.Objectives[0].Progress)
	}
}

func TestKillQuest_NearbyPartyMember_GetsCredit(t *testing.T) {
	// Arrange: p2 is grouped with p1 and on the same quest, but never attacks
	w := newQuestWorld(t)
	w.Join("p2", "Fiston")
	formParty(t, w, "p1", "p2")
	w.AcceptQuest("p1", "cull")
	w.AcceptQuest("p2", "cull")

	// Act
	killMonsters(t, w, "p1", "wolf", 1)

	// Assert
	if q, _ := logEntry(w, "p2", "cull"); q.Objectives[0].Progress != 1 {
		t.Errorf("p2 progress = %d, want 1 (party credit)", q.Objectives[0].Progress)
	}
}

func TestCompleteQuest_NotReady_FailsAndChangesNothing(t *testing.T) {
	// Arrange
	w := newQuestWorld(t)
	w.AcceptQuest("p1", "cull")
	killMonsters(t, w, "p1", "wolf", 1)
	xpBefore := w.players["p1"].XP

	// Act
	err := w.CompleteQuest("p1", "cull")

	// Assert
	if !errors.Is(err, ErrQuestNotReady) {
		t.Errorf("err = %v, want ErrQuestNotReady", err)
	}
	if q, _ := logEntry(w, "p1", "cull"); q.Status != QuestActive || w.players["p1"].XP != xpBefore {
		t.Errorf("quest = %+v, xp = %d: want still active, no XP", q, w.players["p1"].XP)
	}
}

func TestCompleteQuest_FarFromGiver_Fails(t *testing.T) {
	// Arrange
	w := newQuestWorld(t)
	w.AcceptQuest("p1", "cull")
	killMonsters(t, w, "p1", "wolf", 2)
	w.players["p1"].Pos = Vec2{20.5, 1.5}

	// Act
	err := w.CompleteQuest("p1", "cull")

	// Assert
	if !errors.Is(err, ErrOutOfRange) {
		t.Errorf("err = %v, want ErrOutOfRange", err)
	}
}

func TestCompleteQuest_Ready_RewardsAndUnlocksNextQuest(t *testing.T) {
	// Arrange
	w := newQuestWorld(t)
	w.AcceptQuest("p1", "cull")
	killMonsters(t, w, "p1", "wolf", 2)
	w.DrainEvents()
	xpBefore := w.players["p1"].XP

	// Act
	err := w.CompleteQuest("p1", "cull")

	// Assert
	if err != nil {
		t.Fatalf("complete: %v", err)
	}
	p := w.players["p1"]
	if p.XP != xpBefore+testCull.RewardXP {
		t.Errorf("xp = %d, want %d", p.XP, xpBefore+testCull.RewardXP)
	}
	if !slices.Contains(p.bag, "potion") {
		t.Errorf("bag = %v, want the reward potion", p.bag)
	}
	if _, shown := logEntry(w, "p1", "cull"); shown {
		t.Error("cull still in the log, want it gone (done)")
	}
	if q, _ := logEntry(w, "p1", "pelts"); q.Status != QuestAvailable {
		t.Errorf("pelts = %+v, want available (chain unlocked)", q)
	}
	events := w.DrainEvents()
	want := QuestCompleted{Player: "p1", Quest: "cull", Name: "Thinning the Pack", XP: 50}
	if !slices.Contains(events, any(want)) || !slices.Contains(events, any(InventoryChanged{Player: "p1"})) {
		t.Errorf("events = %+v, want QuestCompleted and InventoryChanged", events)
	}
}

func TestCompleteQuest_Twice_Fails(t *testing.T) {
	// Arrange
	w := newQuestWorld(t)
	finishCull(t, w, "p1")

	// Act
	err := w.CompleteQuest("p1", "cull")

	// Assert
	if !errors.Is(err, ErrQuestUnavailable) {
		t.Errorf("err = %v, want ErrQuestUnavailable", err)
	}
}

func TestCollectQuest_ProgressFollowsTheBag_TurnInTakesItems(t *testing.T) {
	// Arrange
	w := newQuestWorld(t)
	finishCull(t, w, "p1")
	w.AcceptQuest("p1", "pelts")
	w.DrainEvents()

	// Act: pick up 3 pelts (one more than needed)
	for range 3 {
		w.GiveItem("p1", "wolf_pelt")
	}

	// Assert: the bag change refreshed the quest log, now ready at 2/2
	if !slices.Contains(w.DrainEvents(), any(QuestsChanged{Player: "p1"})) {
		t.Error("want a QuestsChanged event when a pelt enters the bag")
	}
	if q, _ := logEntry(w, "p1", "pelts"); q.Status != QuestReady || q.Objectives[0].Progress != 2 {
		t.Errorf("pelts = %+v, want ready 2/2", q)
	}

	// Act: turn in
	if err := w.CompleteQuest("p1", "pelts"); err != nil {
		t.Fatalf("complete: %v", err)
	}

	// Assert: exactly 2 pelts were taken
	if n := w.players["p1"].countItem("wolf_pelt"); n != 1 {
		t.Errorf("pelts left = %d, want 1", n)
	}
}

func TestCompleteQuest_BagFull_FailsAndKeepsEverything(t *testing.T) {
	// Arrange: quest ready, but no room for the reward potion
	w := newQuestWorld(t)
	w.AcceptQuest("p1", "cull")
	killMonsters(t, w, "p1", "wolf", 2)
	p := w.players["p1"]
	for len(p.bag) < BagSize {
		p.bag = append(p.bag, "wolf_pelt")
	}

	// Act
	err := w.CompleteQuest("p1", "cull")

	// Assert
	if !errors.Is(err, ErrBagFull) {
		t.Errorf("err = %v, want ErrBagFull", err)
	}
	if q, _ := logEntry(w, "p1", "cull"); q.Status != QuestReady || len(p.bag) != BagSize {
		t.Errorf("quest = %+v, bag = %d: want still ready, bag untouched", q, len(p.bag))
	}
}

func TestQuest_MinLevel_UnlocksOnLevelUp(t *testing.T) {
	// Arrange
	w := newQuestWorld(t)
	if _, shown := logEntry(w, "p1", "alpha"); shown {
		t.Fatal("alpha shown at level 1, want hidden")
	}

	// Act: enough XP for level 3
	w.gainXP(w.players["p1"], xpTable[1])

	// Assert
	if q, _ := logEntry(w, "p1", "alpha"); q.Status != QuestAvailable {
		t.Errorf("alpha = %+v, want available at level 3", q)
	}
	if !slices.Contains(w.DrainEvents(), any(QuestsChanged{Player: "p1"})) {
		t.Error("want a QuestsChanged event on level up")
	}
}

func TestUseItem_QuestItem_Refused(t *testing.T) {
	// Arrange
	w := newQuestWorld(t)
	w.GiveItem("p1", "wolf_pelt")

	// Act
	err := w.UseItem("p1", 0)

	// Assert
	if !errors.Is(err, ErrInvalidItem) || w.players["p1"].countItem("wolf_pelt") != 1 {
		t.Errorf("err = %v, want ErrInvalidItem and the pelt kept", err)
	}
}

func TestNPCs_SortedByID(t *testing.T) {
	// Arrange
	w := newQuestWorld(t)
	w.AddNPC(NPC{ID: "aaron", Name: "Aaron", Pos: Vec2{5.5, 1.5}})

	// Act
	npcs := w.NPCs()

	// Assert
	if len(npcs) != 2 || npcs[0].ID != "aaron" || npcs[1].ID != "elder" {
		t.Errorf("npcs = %+v, want aaron then elder", npcs)
	}
}

func TestAbandonQuest_Active_BecomesAvailableAndProgressIsLost(t *testing.T) {
	// Arrange: one wolf killed, then the player walks far from the Elder
	w := newQuestWorld(t)
	w.AcceptQuest("p1", "cull")
	killMonsters(t, w, "p1", "wolf", 1)
	w.players["p1"].Pos = Vec2{20.5, 1.5}
	w.DrainEvents()

	// Act: abandoning works anywhere
	err := w.AbandonQuest("p1", "cull")

	// Assert
	if err != nil {
		t.Fatalf("abandon: %v", err)
	}
	if q, _ := logEntry(w, "p1", "cull"); q.Status != QuestAvailable {
		t.Errorf("cull = %+v, want available again", q)
	}
	if !slices.Contains(w.DrainEvents(), any(QuestsChanged{Player: "p1"})) {
		t.Error("want a QuestsChanged event")
	}

	// Act: walk back and accept again
	w.players["p1"].Pos = Vec2{1.5, 1.5}
	w.AcceptQuest("p1", "cull")

	// Assert: the old kill is forgotten
	if q, _ := logEntry(w, "p1", "cull"); q.Objectives[0].Progress != 0 {
		t.Errorf("progress = %d, want 0 after re-accepting", q.Objectives[0].Progress)
	}
}

func TestAbandonQuest_CollectQuest_KeepsItemsInBag(t *testing.T) {
	// Arrange
	w := newQuestWorld(t)
	finishCull(t, w, "p1")
	w.AcceptQuest("p1", "pelts")
	w.GiveItem("p1", "wolf_pelt")

	// Act
	w.AbandonQuest("p1", "pelts")

	// Assert
	if n := w.players["p1"].countItem("wolf_pelt"); n != 1 {
		t.Errorf("pelts = %d, want 1 (kept)", n)
	}
}

func TestAbandonQuest_NotActive_Fails(t *testing.T) {
	cases := []struct {
		name    string
		arrange func(t *testing.T, w *World)
		quest   string
	}{
		{"never accepted", func(t *testing.T, w *World) {}, "cull"},
		{"unknown quest", func(t *testing.T, w *World) {}, "dragon"},
		{"already done", finishCullFor("p1"), "cull"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			w := newQuestWorld(t)
			tc.arrange(t, w)

			// Act
			err := w.AbandonQuest("p1", tc.quest)

			// Assert
			if !errors.Is(err, ErrQuestUnavailable) {
				t.Errorf("err = %v, want ErrQuestUnavailable", err)
			}
		})
	}
}

func finishCullFor(player EntityID) func(t *testing.T, w *World) {
	return func(t *testing.T, w *World) { finishCull(t, w, player) }
}
