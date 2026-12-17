package world

// Loot and inventory.
//
//	monster dies --roll its loot table--> GroundLoot (a bag on the floor)
//	player clicks the bag (in range) ---> item goes into the player's bag
//	player uses a bag item -------------> potion: consumed / gear: equipped
//
// Items are data (content/items.json). Equipment adds flat bonuses:
//   - Attack:    added to basic attacks and damaging abilities (not heals)
//   - BonusHP:   added to max HP
//   - BonusMana: added to max mana
//
// Randomness: loot rolls use the world's own seeded random generator, never
// a global one. Tests seed it to get the same drops every run; the server
// seeds it from the clock (time stays out of this package).

import (
	"errors"
	"fmt"
	"sort"
)

// ItemSlot is where an item goes. "consumable" items are used up instead.
type ItemSlot string

const (
	SlotWeapon     ItemSlot = "weapon"
	SlotArmor      ItemSlot = "armor"
	SlotTrinket    ItemSlot = "trinket"
	SlotConsumable ItemSlot = "consumable"
	SlotQuest      ItemSlot = "quest" // quest items: carried and handed in, never used
)

const (
	BagSize      = 16   // items a player can carry, equipped ones excluded
	PickupRange  = 1.5  // tiles, centre to centre
	LootDespawn  = 60.0 // seconds a bag stays on the ground
	lootScatter  = 0.35 // tiles between bags dropped by the same monster
	maxLootDrops = 4    // bags one monster can drop at once (scatter limit)
)

var (
	ErrBagFull     = errors.New("world: bag is full")
	ErrInvalidItem = errors.New("world: invalid item")
)

// Item describes one kind of item. It comes from data files, not code.
type Item struct {
	ID          string
	Name        string
	Slot        ItemSlot
	Attack      int
	BonusHP     int
	BonusMana   int
	Heal        int // consumables: HP restored
	RestoreMana int // consumables: mana restored
}

// LootEntry is one line of a monster's loot table.
type LootEntry struct {
	Item   string
	Chance float64 // 0..1, rolled independently for each entry
}

// GroundLoot is an item lying on the floor, waiting to be picked up.
type GroundLoot struct {
	ID        EntityID
	Item      string
	Pos       Vec2
	expiresAt float64
}

// LootState is the public view of a ground bag (snapshots).
type LootState struct {
	ID   EntityID
	Item string
	Name string
	Pos  Vec2
}

// InventoryChanged is recorded when a player's bag or equipment changes, so
// the game loop can send that player their new inventory.
type InventoryChanged struct{ Player EntityID }

// ItemLooted is recorded when a player picks up an item.
type ItemLooted struct {
	Player EntityID
	Item   string
	Name   string
}

// AddItem registers an item kind so it can drop and be used.
func (w *World) AddItem(it Item) { w.items[it.ID] = it }

// Seed resets the random generator used for loot rolls.
func (w *World) Seed(seed uint64) { w.pcg.Seed(seed, seed^0x9e3779b97f4a7c15) }

// GiveItem puts an item in a player's bag (starting items, tests).
func (w *World) GiveItem(id EntityID, itemID string) error {
	p, ok := w.players[id]
	if !ok {
		return ErrAttackerNotFound
	}
	if _, ok := w.items[itemID]; !ok {
		return fmt.Errorf("%w: %q", ErrInvalidItem, itemID)
	}
	if len(p.bag) >= BagSize {
		return ErrBagFull
	}
	p.bag = append(p.bag, itemID)
	w.inventoryChanged(p)
	return nil
}

// dropLoot rolls a dead monster's loot table and scatters the winners on the
// ground around its corpse.
func (w *World) dropLoot(m *Monster) {
	dropped := 0
	for _, entry := range m.stats.Loot {
		if dropped >= maxLootDrops || w.rng.Float64() >= entry.Chance {
			continue
		}
		w.nextLootID++
		id := EntityID(fmt.Sprintf("l%d", w.nextLootID))
		// Spread bags on a little line so they don't hide each other.
		offset := Vec2{X: (float64(dropped) - 0.5) * lootScatter}
		w.loot[id] = &GroundLoot{ID: id, Item: entry.Item, Pos: m.Pos.Add(offset), expiresAt: w.now + LootDespawn}
		dropped++
	}
}

func (w *World) despawnLoot() {
	for id, l := range w.loot {
		if w.now >= l.expiresAt {
			delete(w.loot, id)
		}
	}
}

// PickUp moves a ground bag into a player's inventory.
func (w *World) PickUp(playerID, lootID EntityID) error {
	p, ok := w.players[playerID]
	if !ok {
		return ErrAttackerNotFound
	}
	l, ok := w.loot[lootID]
	if !ok {
		return ErrTargetNotFound
	}
	if p.Pos.Dist(l.Pos) > PickupRange {
		return ErrOutOfRange
	}
	if len(p.bag) >= BagSize {
		return ErrBagFull
	}
	delete(w.loot, lootID)
	p.bag = append(p.bag, l.Item)
	w.events = append(w.events, ItemLooted{Player: p.ID, Item: l.Item, Name: w.items[l.Item].Name})
	w.inventoryChanged(p)
	return nil
}

// UseItem uses the item at bag[index]: a consumable is drunk, gear is
// equipped (whatever was in that slot goes back into the bag, in its place).
func (w *World) UseItem(playerID EntityID, index int) error {
	p, ok := w.players[playerID]
	if !ok {
		return ErrAttackerNotFound
	}
	if index < 0 || index >= len(p.bag) {
		return ErrInvalidItem
	}
	it := w.items[p.bag[index]]
	if it.Slot == SlotQuest {
		return ErrInvalidItem // quest items are handed in, not used
	}

	if it.Slot == SlotConsumable {
		if it.Heal > 0 && it.RestoreMana == 0 && p.HP >= p.MaxHP {
			return ErrFullHealth
		}
		p.bag = append(p.bag[:index], p.bag[index+1:]...)
		healed := min(it.Heal, p.MaxHP-p.HP)
		p.HP += healed
		p.Mana = min(p.Mana+float64(it.RestoreMana), float64(p.MaxMana))
		if healed > 0 {
			w.events = append(w.events, Healed{Source: p.ID, Target: p.ID, Amount: healed})
		}
		w.inventoryChanged(p)
		return nil
	}

	// Gear: swap with the equipped item, which takes the bag slot.
	if old, ok := p.equipment[it.Slot]; ok {
		p.bag[index] = old
	} else {
		p.bag = append(p.bag[:index], p.bag[index+1:]...)
	}
	p.equipment[it.Slot] = it.ID
	w.recalcStats(p)
	w.inventoryChanged(p)
	return nil
}

// Unequip moves an equipped item back into the bag.
func (w *World) Unequip(playerID EntityID, slot ItemSlot) error {
	p, ok := w.players[playerID]
	if !ok {
		return ErrAttackerNotFound
	}
	itemID, ok := p.equipment[slot]
	if !ok {
		return ErrInvalidItem
	}
	if len(p.bag) >= BagSize {
		return ErrBagFull
	}
	delete(p.equipment, slot)
	p.bag = append(p.bag, itemID)
	w.recalcStats(p)
	w.inventoryChanged(p)
	return nil
}

// recalcStats derives max HP and mana from class, level AND equipment.
// Keeping one function as the single source of truth avoids drift bugs like
// "level up forgot the armor bonus".
func (w *World) recalcStats(p *Player) {
	bonusHP, bonusMana, attack := 0, 0, 0
	for _, id := range p.equipment {
		bonusHP += w.items[id].BonusHP
		bonusMana += w.items[id].BonusMana
		attack += w.items[id].Attack
	}
	p.gearAttack = attack
	p.MaxHP = p.class.maxHP(p.Level) + bonusHP
	p.MaxMana = p.class.maxMana(p.Level) + bonusMana
	p.HP = min(p.HP, p.MaxHP)
	p.Mana = min(p.Mana, float64(p.MaxMana))
}

// attackBonus is the extra damage from equipped gear.
func (p *Player) attackBonus() int {
	return p.gearAttack
}

// Inventory returns a player's bag (in order) and equipped items.
func (w *World) Inventory(id EntityID) (bag []Item, equipped map[ItemSlot]Item, ok bool) {
	p, ok := w.players[id]
	if !ok {
		return nil, nil, false
	}
	bag = make([]Item, len(p.bag))
	for i, itemID := range p.bag {
		bag[i] = w.items[itemID]
	}
	equipped = make(map[ItemSlot]Item, len(p.equipment))
	for slot, itemID := range p.equipment {
		equipped[slot] = w.items[itemID]
	}
	return bag, equipped, true
}

func (w *World) lootStates() []LootState {
	out := make([]LootState, 0, len(w.loot))
	for _, l := range w.loot {
		out = append(out, LootState{ID: l.ID, Item: l.Item, Name: w.items[l.Item].Name, Pos: l.Pos})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
