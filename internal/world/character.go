package world

// Characters: what survives when a player disconnects.
//
// This package still does no I/O. It only knows how to EXPORT a player into a
// plain value and how to RESTORE one from it. Where that value is stored (file,
// database...) is someone else's job: see internal/game and internal/storage.
//
// What we save, and what we don't:
//   - Saved: XP, position, HP, mana, bag, equipment, quests.
//   - Not saved because it is DERIVED: level (from XP), max HP, max mana and
//     attack (from class, level and gear). Storing them would create two
//     versions of the truth. As a bonus, rebalancing classes.json applies to
//     existing characters.
//   - Not saved because it is TEMPORARY: effects, cooldowns, party. Entity IDs
//     like "p1" are given again on every join, so nothing may refer to them.

import (
	"maps"
	"slices"
)

// Character is a snapshot of a player's lasting progress.
type Character struct {
	Name       string
	Class      string
	XP         int
	Pos        Vec2
	HP         int
	Mana       float64
	Bag        []string // item IDs, in order
	Equipment  map[ItemSlot]string
	Quests     map[string][]int // active quests: kill count per objective
	QuestsDone []string         // sorted
}

// HasClass reports whether players can join with this class ("" = default).
func (w *World) HasClass(id string) bool {
	_, ok := w.classes[id]
	return ok || id == ""
}

// ExportCharacter copies a player's lasting progress.
//
// Every map and slice is CLONED. The result leaves the game loop to be written
// by another goroutine; sharing the bag or a quest counter with the live player
// would be a data race (one goroutine reads while the other writes).
func (w *World) ExportCharacter(id EntityID) (Character, bool) {
	p, ok := w.players[id]
	if !ok {
		return Character{}, false
	}
	return Character{
		Name: p.Name, Class: p.class.ID, XP: p.XP,
		Pos: p.Pos, HP: p.HP, Mana: p.Mana,
		Bag:        slices.Clone(p.bag),
		Equipment:  maps.Clone(p.equipment),
		Quests:     cloneCounters(p.quests),
		QuestsDone: slices.Sorted(maps.Keys(p.questsDone)),
	}, true
}

// Restore adds a returning player to the world.
//
// The game content may have changed since the save: an item was deleted, a
// quest has one more objective, the map has a new wall. A save is therefore
// checked against today's content, not trusted. The IDs of items and quests
// that no longer exist are returned, so the caller can log them.
func (w *World) Restore(id EntityID, name, classID string, c Character) (dropped []string, err error) {
	p, err := w.JoinAs(id, name, classID)
	if err != nil {
		return nil, err
	}

	p.XP = max(0, c.XP)
	for p.Level < MaxLevel && p.XP >= xpForNextLevel(p.Level) {
		p.Level++ // not gainXP: no "level up" events, no free heal
	}

	p.bag = nil // JoinAs gave starting items: only new characters get them
	for _, itemID := range c.Bag {
		if _, known := w.items[itemID]; !known {
			dropped = append(dropped, itemID)
			continue
		}
		p.bag = append(p.bag, itemID)
	}
	for _, slot := range slices.Sorted(maps.Keys(c.Equipment)) {
		itemID := c.Equipment[slot]
		switch it, known := w.items[itemID]; {
		case !known:
			dropped = append(dropped, itemID)
		case it.Slot != slot:
			p.bag = append(p.bag, itemID) // the item changed slot: take it off
		default:
			p.equipment[slot] = itemID
		}
	}

	for _, questID := range slices.Sorted(maps.Keys(c.Quests)) {
		q, known := w.quests[questID]
		if !known {
			dropped = append(dropped, questID)
			continue
		}
		// Sized from today's quest: a shorter slice would crash creditKill.
		kills := make([]int, len(q.Objectives))
		copy(kills, c.Quests[questID])
		p.quests[questID] = kills
	}
	for _, questID := range c.QuestsDone {
		p.questsDone[questID] = true
	}

	w.recalcStats(p) // level and gear are in place: compute max HP and mana
	p.HP = min(max(1, c.HP), p.MaxHP)
	p.Mana = min(max(0, c.Mana), float64(p.MaxMana))
	// The map may have changed too: the old position can now be inside a tree, or
	// in a clearing with no way out. Then the player starts at the spawn point.
	_, reachable := w.grid.FindPath(tileOf(w.spawn), tileOf(c.Pos), w.grid.Width*w.grid.Height)
	if reachable && w.canOccupy(c.Pos) {
		p.Pos = c.Pos
	}
	return dropped, nil
}

func cloneCounters(in map[string][]int) map[string][]int {
	out := make(map[string][]int, len(in))
	for k, v := range in {
		out[k] = slices.Clone(v) // maps.Clone alone would share the inner slices
	}
	return out
}
