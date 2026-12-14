package world

// Quests: goals handed out by NPCs.
//
//	         prerequisite done + level high enough
//	locked ─────────────────────────────────────────> available
//	                                                      │ AcceptQuest (near the giver)
//	                                                      v
//	                       objectives all met         active ──(kill / loot)──┐
//	          ready <──────────────────────────────── (progress)  <───────────┘
//	            │ CompleteQuest (near the giver): take collected items,
//	            v                                  give XP + reward items
//	          done (never offered again)
//
//	active or ready ──AbandonQuest (anywhere)──> available again (progress lost)
//
// Two design choices worth noticing:
//
//  1. The status is COMPUTED, never stored. A player only stores which quests
//     are active (with kill counters) and which are done. "Available",
//     "locked" and "ready" are derived from that, the player's level and their
//     bag each time we ask. Storing them would mean keeping them in sync with
//     every level-up, every loot, every equip... and one forgotten update is a
//     bug. Deriving them makes such bugs impossible.
//
//  2. Objectives are of two kinds, and they track progress differently:
//     - kill:    a COUNTER, bumped when the player gets credit for a kill
//                (same rule as kill XP: attackers + nearby party members).
//                A kill is an event that happened once; nothing else remembers it.
//     - collect: DERIVED from the bag ("how many wolf pelts do you carry?").
//                Drop or use the items and the progress goes down, like in WoW.
//                No counter to keep in sync.

import (
	"errors"
	"sort"
)

// QuestRange is how close (in tiles) a player must stand to an NPC to accept
// or turn in its quests.
const QuestRange = 3.0

var (
	ErrQuestUnavailable = errors.New("world: quest not available")
	ErrQuestNotReady    = errors.New("world: quest objectives not complete")
)

// NPC is a friendly, static character players talk to. It has no HP and no AI.
type NPC struct {
	ID   EntityID
	Name string
	Pos  Vec2
}

// ObjectiveKind says how an objective is fulfilled.
type ObjectiveKind string

const (
	ObjectiveKill    ObjectiveKind = "kill"    // Target is a monster kind
	ObjectiveCollect ObjectiveKind = "collect" // Target is an item ID
)

// Objective is one thing a quest asks for: "kill 5 wolf", "collect 4 wolf_pelt".
type Objective struct {
	Kind   ObjectiveKind
	Target string // monster kind or item ID
	Name   string // display name ("Wolf", "Wolf Pelt"), filled from content
	Count  int
}

// Quest describes one quest. It comes from data files (content/quests.json).
type Quest struct {
	ID          string
	Name        string
	Description string
	Giver       EntityID // NPC that offers it and takes it back
	Requires    string   // quest that must be done first ("" = none): quest chains
	MinLevel    int
	Objectives  []Objective
	RewardXP    int
	RewardItems []string // item IDs
}

// QuestStatus is where a player stands on one quest.
type QuestStatus string

const (
	QuestLocked    QuestStatus = "locked"    // prerequisite or level missing (not shown)
	QuestAvailable QuestStatus = "available" // can be accepted
	QuestActive    QuestStatus = "active"    // accepted, objectives in progress
	QuestReady     QuestStatus = "ready"     // every objective met: go turn it in
	QuestDone      QuestStatus = "done"      // turned in (not shown)
)

// QuestsChanged is recorded when a player's quest log may have changed, so the
// game loop can send them a fresh copy. Recording it "too often" is harmless:
// the game sends at most one quest log per player per tick.
type QuestsChanged struct{ Player EntityID }

// QuestCompleted is recorded when a player turns in a quest.
type QuestCompleted struct {
	Player EntityID
	Quest  string
	Name   string
	XP     int
}

// ObjectiveState is an objective plus the player's progress on it.
type ObjectiveState struct {
	Objective
	Progress int // 0..Count
}

// QuestState is the public view of one quest in a player's quest log.
type QuestState struct {
	ID          string
	Name        string
	Description string
	Giver       EntityID
	Status      QuestStatus
	Objectives  []ObjectiveState
	RewardXP    int
	RewardItems []Item
}

// AddNPC places an NPC in the world.
func (w *World) AddNPC(npc NPC) { w.npcs[npc.ID] = &npc }

// AddQuest registers a quest so NPCs can offer it.
func (w *World) AddQuest(q Quest) { w.quests[q.ID] = q }

// NPCs lists every NPC, sorted by ID (sent once to joining clients).
func (w *World) NPCs() []NPC {
	out := make([]NPC, 0, len(w.npcs))
	for _, n := range w.npcs {
		out = append(out, *n)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// AcceptQuest starts a quest for a player standing near its giver.
func (w *World) AcceptQuest(playerID EntityID, questID string) error {
	p, ok := w.players[playerID]
	if !ok {
		return ErrAttackerNotFound
	}
	q, ok := w.quests[questID]
	if !ok || w.questStatus(p, q) != QuestAvailable {
		return ErrQuestUnavailable
	}
	if err := w.checkNearGiver(p, q); err != nil {
		return err
	}
	p.quests[q.ID] = make([]int, len(q.Objectives))
	w.events = append(w.events, QuestsChanged{Player: p.ID})
	return nil
}

// CompleteQuest turns in a ready quest: collected items are taken, XP and
// reward items are given.
//
// Notice the shape: EVERY check happens first, and only then do we change
// anything. If the bag check failed after we had already removed the pelts,
// the player would lose them for nothing. "Validate, then mutate" gives us
// all-or-nothing behavior without needing a rollback.
func (w *World) CompleteQuest(playerID EntityID, questID string) error {
	p, ok := w.players[playerID]
	if !ok {
		return ErrAttackerNotFound
	}
	q, ok := w.quests[questID]
	if !ok {
		return ErrQuestUnavailable
	}
	switch w.questStatus(p, q) {
	case QuestReady:
	case QuestActive:
		return ErrQuestNotReady
	default:
		return ErrQuestUnavailable
	}
	if err := w.checkNearGiver(p, q); err != nil {
		return err
	}
	handedIn := 0
	for _, o := range q.Objectives {
		if o.Kind == ObjectiveCollect {
			handedIn += o.Count
		}
	}
	if len(p.bag)-handedIn+len(q.RewardItems) > BagSize {
		return ErrBagFull
	}

	// Every check passed: apply the whole turn-in.
	for _, o := range q.Objectives {
		if o.Kind == ObjectiveCollect {
			p.removeItems(o.Target, o.Count)
		}
	}
	p.bag = append(p.bag, q.RewardItems...)
	delete(p.quests, q.ID)
	p.questsDone[q.ID] = true

	w.events = append(w.events, QuestCompleted{Player: p.ID, Quest: q.ID, Name: q.Name, XP: q.RewardXP})
	if handedIn > 0 || len(q.RewardItems) > 0 {
		w.inventoryChanged(p)
	}
	w.events = append(w.events, QuestsChanged{Player: p.ID})
	// XP last, so a "level up" notice comes after the "quest complete" one.
	w.gainXP(p, q.RewardXP)
	return nil
}

// AbandonQuest drops an active (or ready) quest. It works anywhere, no need
// to walk back to the giver. Kill progress is lost, but collected items stay
// in the bag: they are the player's, and they count again on re-accept.
//
// There is nothing else to clean up, and that is the payoff of deriving the
// status (see the top of this file): deleting the one stored entry is enough
// for questStatus to answer "available" again, since the prerequisite and
// level checks still pass.
func (w *World) AbandonQuest(playerID EntityID, questID string) error {
	p, ok := w.players[playerID]
	if !ok {
		return ErrAttackerNotFound
	}
	if _, active := p.quests[questID]; !active {
		return ErrQuestUnavailable // unknown, never accepted, or already done
	}
	delete(p.quests, questID)
	w.events = append(w.events, QuestsChanged{Player: p.ID})
	return nil
}

// QuestLog returns the quests a player can see (available, active or ready),
// sorted by ID. Locked and done quests are left out.
func (w *World) QuestLog(playerID EntityID) ([]QuestState, bool) {
	p, ok := w.players[playerID]
	if !ok {
		return nil, false
	}
	var out []QuestState
	for _, q := range w.quests {
		status := w.questStatus(p, q)
		if status == QuestLocked || status == QuestDone {
			continue
		}
		qs := QuestState{
			ID: q.ID, Name: q.Name, Description: q.Description, Giver: q.Giver,
			Status: status, RewardXP: q.RewardXP,
			Objectives: make([]ObjectiveState, len(q.Objectives)),
		}
		for i, o := range q.Objectives {
			qs.Objectives[i] = ObjectiveState{Objective: o, Progress: w.objectiveProgress(p, q, i)}
		}
		for _, itemID := range q.RewardItems {
			qs.RewardItems = append(qs.RewardItems, w.items[itemID])
		}
		out = append(out, qs)
	}
	// Go map iteration order is random: sort so the log is stable.
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, true
}

// questStatus derives a player's status on a quest (see the diagram on top).
func (w *World) questStatus(p *Player, q Quest) QuestStatus {
	if p.questsDone[q.ID] {
		return QuestDone
	}
	if _, active := p.quests[q.ID]; active {
		for i, o := range q.Objectives {
			if w.objectiveProgress(p, q, i) < o.Count {
				return QuestActive
			}
		}
		return QuestReady
	}
	if q.Requires != "" && !p.questsDone[q.Requires] {
		return QuestLocked
	}
	if p.Level < q.MinLevel {
		return QuestLocked
	}
	return QuestAvailable
}

// objectiveProgress is how far a player is on objective i of a quest, capped
// at the objective's count. Only accepted quests make progress: wolves killed
// or pelts carried before accepting don't count.
func (w *World) objectiveProgress(p *Player, q Quest, i int) int {
	kills, active := p.quests[q.ID]
	if !active {
		return 0
	}
	o := q.Objectives[i]
	switch o.Kind {
	case ObjectiveKill:
		return min(kills[i], o.Count)
	case ObjectiveCollect:
		return min(p.countItem(o.Target), o.Count)
	}
	return 0
}

// creditKill bumps the matching kill objectives of a player's active quests.
// It is called from rewardKill for everyone who gets XP for the kill, so the
// rule "who gets credit?" lives in ONE place for both XP and quests.
func (w *World) creditKill(p *Player, kind string) {
	changed := false
	// Map iteration order doesn't matter here: each quest is updated on its
	// own and at most one QuestsChanged is recorded, whatever the order.
	for questID, kills := range p.quests {
		q := w.quests[questID]
		for i, o := range q.Objectives {
			if o.Kind == ObjectiveKill && o.Target == kind && kills[i] < o.Count {
				kills[i]++
				changed = true
			}
		}
	}
	if changed {
		w.events = append(w.events, QuestsChanged{Player: p.ID})
	}
}

// inventoryChanged records that a player's bag or equipment changed. Collect
// objectives are derived from the bag, so their quest log may have changed
// too: we tell the game loop about both.
func (w *World) inventoryChanged(p *Player) {
	w.events = append(w.events, InventoryChanged{Player: p.ID})
	if w.hasCollectQuest(p) {
		w.events = append(w.events, QuestsChanged{Player: p.ID})
	}
}

func (w *World) hasCollectQuest(p *Player) bool {
	for questID := range p.quests {
		for _, o := range w.quests[questID].Objectives {
			if o.Kind == ObjectiveCollect {
				return true
			}
		}
	}
	return false
}

// checkNearGiver refuses quest actions far from the quest's NPC: you have to
// walk back to the village to turn in, like in any RPG.
func (w *World) checkNearGiver(p *Player, q Quest) error {
	npc, ok := w.npcs[q.Giver]
	if !ok {
		return ErrQuestUnavailable // bad data: content validation prevents it
	}
	if p.Pos.Dist(npc.Pos) > QuestRange {
		return ErrOutOfRange
	}
	return nil
}

// countItem counts how many copies of an item are in the bag (equipped
// items don't count, just like in WoW).
func (p *Player) countItem(itemID string) int {
	n := 0
	for _, id := range p.bag {
		if id == itemID {
			n++
		}
	}
	return n
}

// removeItems removes up to n copies of an item from the bag, keeping the
// order of the other items.
func (p *Player) removeItems(itemID string, n int) {
	kept := p.bag[:0] // filter in place: reuses the same backing array
	for _, id := range p.bag {
		if id == itemID && n > 0 {
			n--
			continue
		}
		kept = append(kept, id)
	}
	p.bag = kept
}
