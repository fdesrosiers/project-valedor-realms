// Package content loads game data (monsters, classes, items, quests, zones)
// from JSON files.
// The game engine reads it; it never hard-codes it.
package content

import (
	"encoding/json"
	"fmt"
	"io/fs"

	"realm/internal/world"
)

// MonsterTemplate describes one kind of monster, as written in monsters.json.
type MonsterTemplate struct {
	Name         string                   `json:"name"`
	MaxHP        int                      `json:"maxHp"`
	Speed        float64                  `json:"speed"`
	BiteDamage   int                      `json:"biteDamage"`
	BiteRange    float64                  `json:"biteRange"`
	BiteCooldown float64                  `json:"biteCooldown"`
	LeashRadius  float64                  `json:"leashRadius"`
	XP           int                      `json:"xp"`
	RespawnDelay float64                  `json:"respawnDelay"`
	Elite        bool                     `json:"elite,omitempty"`
	Loot         []LootTemplate           `json:"loot,omitempty"`
	Abilities    []MonsterAbilityTemplate `json:"abilities,omitempty"`
	Boss         bool                     `json:"boss,omitempty"`
	Phases       []PhaseTemplate          `json:"phases,omitempty"` // by decreasing belowHp
}

// PhaseTemplate changes a monster when its health drops. Fields left out keep
// the monster\'s normal value; abilities replace the whole list.
type PhaseTemplate struct {
	Name         string                   `json:"name"`
	BelowHP      float64                  `json:"belowHp"` // share of max HP, 0.3 = 30%
	Speed        float64                  `json:"speed,omitempty"`
	BiteDamage   int                      `json:"biteDamage,omitempty"`
	BiteCooldown float64                  `json:"biteCooldown,omitempty"`
	Abilities    []MonsterAbilityTemplate `json:"abilities,omitempty"`
}

// LootTemplate is one line of a monster's loot table.
type LootTemplate struct {
	Item   string  `json:"item"`   // key in items.json
	Chance float64 `json:"chance"` // 0 < chance <= 1
}

// MonsterAbilityTemplate describes one monster skill ("howl", "charge", "slam").
type MonsterAbilityTemplate struct {
	ID       string          `json:"id"`
	Name     string          `json:"name"`
	Kind     string          `json:"kind"`
	Cooldown float64         `json:"cooldown"`
	Range    float64         `json:"range"`
	MinRange float64         `json:"minRange,omitempty"`
	CastTime float64         `json:"castTime,omitempty"` // slam: wind-up in seconds
	Radius   float64         `json:"radius,omitempty"`   // slam: size of the danger zone
	Target   string          `json:"target,omitempty"`   // slam: "random", or left out for the chased player
	Power    int             `json:"power,omitempty"`
	Effect   *EffectTemplate `json:"effect,omitempty"`
}

// EffectTemplate is a status effect attached to an ability.
type EffectTemplate struct {
	Kind      string  `json:"kind"` // "slow", "dot", "shield", "stun", "taunt"
	Duration  float64 `json:"duration"`
	Magnitude float64 `json:"magnitude,omitempty"`
}

// ItemTemplate describes one item, as written in items.json.
type ItemTemplate struct {
	Name        string `json:"name"`
	Slot        string `json:"slot"` // "weapon", "armor", "trinket", "consumable", "quest"
	Attack      int    `json:"attack,omitempty"`
	BonusHP     int    `json:"bonusHp,omitempty"`
	BonusMana   int    `json:"bonusMana,omitempty"`
	Heal        int    `json:"heal,omitempty"`
	RestoreMana int    `json:"restoreMana,omitempty"`
}

// AbilityTemplate describes one class ability, as written in classes.json.
type AbilityTemplate struct {
	ID       string          `json:"id"`
	Name     string          `json:"name"`
	Kind     string          `json:"kind"` // "damage", "aoe", "heal", "buff", "taunt"
	ManaCost int             `json:"manaCost"`
	Cooldown float64         `json:"cooldown"`
	Range    float64         `json:"range"`
	Power    int             `json:"power"`
	Effect   *EffectTemplate `json:"effect,omitempty"`
}

// ClassTemplate describes one player class, as written in classes.json.
type ClassTemplate struct {
	Name          string            `json:"name"`
	BaseHP        int               `json:"baseHp"`
	HPPerLevel    int               `json:"hpPerLevel"`
	BaseMana      int               `json:"baseMana"`
	ManaPerLevel  int               `json:"manaPerLevel"`
	ManaRegen     float64           `json:"manaRegen"`
	Abilities     []AbilityTemplate `json:"abilities"`
	StartingItems []string          `json:"startingItems,omitempty"`
}

// Spawn is one monster placement in a zone.
type Spawn struct {
	Monster string  `json:"monster"` // key in monsters.json
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
}

// NPCSpawn places a friendly NPC (a quest giver) in a zone.
type NPCSpawn struct {
	ID   string  `json:"id"` // referenced by quests' "giver"
	Name string  `json:"name"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
}

// Point is a position in tiles.
type Point struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// RegionTemplate is a named rectangle of the map. The first match wins.
type RegionTemplate struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Subtitle string  `json:"subtitle,omitempty"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Width    float64 `json:"width"`
	Height   float64 `json:"height"`
}

// Region converts a template into the world's region.
func (r RegionTemplate) Region() world.Region {
	return world.Region{
		ID: r.ID, Name: r.Name, Subtitle: r.Subtitle,
		Pos: world.Vec2{X: r.X, Y: r.Y}, Size: world.Vec2{X: r.Width, Y: r.Height},
	}
}

// TileTemplate explains one character of the map files.
type TileTemplate struct {
	Name    string `json:"name"`
	Blocked bool   `json:"blocked,omitempty"`
}

// Zone is the content of one zone file.
type Zone struct {
	Map     string           `json:"map"`   // text file with one character per tile, see tiles.json
	Start   Point            `json:"start"` // where players appear
	Regions []RegionTemplate `json:"regions,omitempty"`
	Spawns  []Spawn          `json:"spawns"`
	NPCs    []NPCSpawn       `json:"npcs,omitempty"`
}

// QuestTemplate describes one quest, as written in quests.json.
type QuestTemplate struct {
	Name        string              `json:"name"`
	Giver       string              `json:"giver"`              // NPC id in the zone file
	Requires    string              `json:"requires,omitempty"` // quest to finish first
	MinLevel    int                 `json:"minLevel,omitempty"`
	Description string              `json:"description"`
	Objectives  []ObjectiveTemplate `json:"objectives"`
	Rewards     RewardTemplate      `json:"rewards"`
}

// ObjectiveTemplate is one quest objective: kill monsters or collect items.
type ObjectiveTemplate struct {
	Kind   string `json:"kind"`   // "kill" or "collect"
	Target string `json:"target"` // monster kind (kill) or item id (collect)
	Count  int    `json:"count"`
}

// RewardTemplate is what turning in a quest gives.
type RewardTemplate struct {
	XP    int      `json:"xp"`
	Items []string `json:"items,omitempty"`
}

// Content is everything loaded at startup.
type Content struct {
	Monsters map[string]MonsterTemplate // key = monster kind, e.g. "wolf"
	Classes  map[string]ClassTemplate   // key = class id, e.g. "warrior"
	Items    map[string]ItemTemplate    // key = item id, e.g. "rusty_sword"
	Quests   map[string]QuestTemplate   // key = quest id, e.g. "wolf_cull"
	Tiles    map[string]TileTemplate    // key = character in the map file, e.g. "T"
	Zone     Zone
	Grid     *world.Grid // built from Tiles and Zone.Map
}

// Load reads monsters.json, classes.json, items.json, quests.json, tiles.json,
// zone1.json and the map it names from fsys and validates them.
// Taking an fs.FS (not a path) lets tests use an in-memory file system.
func Load(fsys fs.FS) (*Content, error) {
	c := &Content{}
	if err := readJSON(fsys, "monsters.json", &c.Monsters); err != nil {
		return nil, err
	}
	if err := readJSON(fsys, "classes.json", &c.Classes); err != nil {
		return nil, err
	}
	if err := readJSON(fsys, "items.json", &c.Items); err != nil {
		return nil, err
	}
	if err := readJSON(fsys, "quests.json", &c.Quests); err != nil {
		return nil, err
	}
	if err := readJSON(fsys, "tiles.json", &c.Tiles); err != nil {
		return nil, err
	}
	if err := readJSON(fsys, "zone1.json", &c.Zone); err != nil {
		return nil, err
	}
	if err := c.validate(); err != nil {
		return nil, err
	}
	grid, err := loadMap(fsys, c.Zone.Map, c.Tiles)
	if err != nil {
		return nil, err
	}
	c.Grid = grid
	if err := c.validatePlaces(); err != nil {
		return nil, err
	}
	return c, nil
}

// Stats converts a template into the world's monster stats.
func (t MonsterTemplate) Stats(kind string) world.MonsterStats {
	return world.MonsterStats{
		Kind:         kind,
		Name:         t.Name,
		MaxHP:        t.MaxHP,
		Speed:        t.Speed,
		BiteDamage:   t.BiteDamage,
		BiteRange:    t.BiteRange,
		BiteCooldown: t.BiteCooldown,
		LeashRadius:  t.LeashRadius,
		XP:           t.XP,
		RespawnDelay: t.RespawnDelay,
		Elite:        t.Elite,
		Loot:         lootEntries(t.Loot),
		Abilities:    monsterAbilities(t.Abilities),
		Boss:         t.Boss,
		Phases:       phases(t.Phases),
	}
}

func phases(ts []PhaseTemplate) []world.MonsterPhase {
	out := make([]world.MonsterPhase, len(ts))
	for i, p := range ts {
		out[i] = world.MonsterPhase{
			Name: p.Name, BelowHP: p.BelowHP, Speed: p.Speed,
			BiteDamage: p.BiteDamage, BiteCooldown: p.BiteCooldown,
		}
		if p.Abilities != nil { // nil means "keep the normal ones"
			out[i].Abilities = monsterAbilities(p.Abilities)
		}
	}
	return out
}

func lootEntries(ts []LootTemplate) []world.LootEntry {
	out := make([]world.LootEntry, len(ts))
	for i, l := range ts {
		out[i] = world.LootEntry{Item: l.Item, Chance: l.Chance}
	}
	return out
}

func monsterAbilities(ts []MonsterAbilityTemplate) []world.MonsterAbility {
	out := make([]world.MonsterAbility, len(ts))
	for i, a := range ts {
		out[i] = world.MonsterAbility{
			ID: a.ID, Name: a.Name, Kind: a.Kind, Cooldown: a.Cooldown,
			Range: a.Range, MinRange: a.MinRange, CastTime: a.CastTime, Radius: a.Radius, Target: a.Target, Power: a.Power, Effect: a.Effect.spec(),
		}
	}
	return out
}

// spec converts an optional effect template (nil stays nil: no effect).
func (e *EffectTemplate) spec() *world.EffectSpec {
	if e == nil {
		return nil
	}
	return &world.EffectSpec{Kind: world.EffectKind(e.Kind), Duration: e.Duration, Magnitude: e.Magnitude}
}

// Item converts an item template into the world's item.
func (t ItemTemplate) Item(id string) world.Item {
	return world.Item{
		ID: id, Name: t.Name, Slot: world.ItemSlot(t.Slot), Attack: t.Attack,
		BonusHP: t.BonusHP, BonusMana: t.BonusMana, Heal: t.Heal, RestoreMana: t.RestoreMana,
	}
}

// Stats converts a class template into the world's class stats.
func (t ClassTemplate) Stats(id string) world.ClassStats {
	abilities := make([]world.Ability, len(t.Abilities))
	for i, a := range t.Abilities {
		abilities[i] = world.Ability{
			ID:       a.ID,
			Name:     a.Name,
			Kind:     world.AbilityKind(a.Kind),
			ManaCost: a.ManaCost,
			Cooldown: a.Cooldown,
			Range:    a.Range,
			Power:    a.Power,
			Effect:   a.Effect.spec(),
		}
	}
	return world.ClassStats{
		ID:            id,
		Name:          t.Name,
		BaseHP:        t.BaseHP,
		HPPerLevel:    t.HPPerLevel,
		BaseMana:      t.BaseMana,
		ManaPerLevel:  t.ManaPerLevel,
		ManaRegen:     t.ManaRegen,
		Abilities:     abilities,
		StartingItems: t.StartingItems,
	}
}

// Quest converts a quest template into the world's quest. Objectives get a
// display name ("Wolf", "Wolf Pelt") looked up in the monster and item data,
// so the client can show it without knowing those files.
func (c *Content) Quest(id string) world.Quest {
	t := c.Quests[id]
	q := world.Quest{
		ID: id, Name: t.Name, Description: t.Description, Giver: world.EntityID(t.Giver),
		Requires: t.Requires, MinLevel: t.MinLevel,
		RewardXP: t.Rewards.XP, RewardItems: t.Rewards.Items,
		Objectives: make([]world.Objective, len(t.Objectives)),
	}
	for i, o := range t.Objectives {
		name := c.Items[o.Target].Name
		if world.ObjectiveKind(o.Kind) == world.ObjectiveKill {
			name = c.Monsters[o.Target].Name
		}
		q.Objectives[i] = world.Objective{Kind: world.ObjectiveKind(o.Kind), Target: o.Target, Name: name, Count: o.Count}
	}
	return q
}

func readJSON(fsys fs.FS, name string, v any) error {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return fmt.Errorf("content: %w", err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("content: %s: %w", name, err)
	}
	return nil
}

// validate catches data mistakes at startup instead of in the middle of a game.
func (c *Content) validate() error {
	for kind, m := range c.Monsters {
		if m.MaxHP <= 0 {
			return fmt.Errorf("content: monster %q: maxHp must be > 0", kind)
		}
		if m.Speed <= 0 {
			return fmt.Errorf("content: monster %q: speed must be > 0", kind)
		}
		for i, l := range m.Loot {
			if _, ok := c.Items[l.Item]; !ok {
				return fmt.Errorf("content: monster %q loot #%d: unknown item %q", kind, i, l.Item)
			}
			if l.Chance <= 0 || l.Chance > 1 {
				return fmt.Errorf("content: monster %q loot #%d: chance must be in (0, 1]", kind, i)
			}
		}
		for i, a := range m.Abilities {
			if err := validateMonsterAbility(a); err != nil {
				return fmt.Errorf("content: monster %q ability #%d: %w", kind, i, err)
			}
		}
		if err := validatePhases(m.Phases); err != nil {
			return fmt.Errorf("content: monster %q: %w", kind, err)
		}
	}
	for id, it := range c.Items {
		if err := validateItem(it); err != nil {
			return fmt.Errorf("content: item %q: %w", id, err)
		}
	}
	if len(c.Classes) == 0 {
		return fmt.Errorf("content: classes.json must define at least one class")
	}
	for id, cl := range c.Classes {
		if cl.BaseHP <= 0 {
			return fmt.Errorf("content: class %q: baseHp must be > 0", id)
		}
		if cl.HPPerLevel < 0 {
			return fmt.Errorf("content: class %q: hpPerLevel must be >= 0", id)
		}
		if cl.BaseMana < 0 {
			return fmt.Errorf("content: class %q: baseMana must be >= 0", id)
		}
		if cl.ManaPerLevel < 0 {
			return fmt.Errorf("content: class %q: manaPerLevel must be >= 0", id)
		}
		if cl.ManaRegen < 0 {
			return fmt.Errorf("content: class %q: manaRegen must be >= 0", id)
		}
		seenAbilities := make(map[string]bool, len(cl.Abilities))
		for i, a := range cl.Abilities {
			if a.ID == "" {
				return fmt.Errorf("content: class %q ability #%d: id is required", id, i)
			}
			if seenAbilities[a.ID] {
				return fmt.Errorf("content: class %q: duplicate ability %q", id, a.ID)
			}
			seenAbilities[a.ID] = true
			if a.Name == "" {
				return fmt.Errorf("content: class %q ability %q: name is required", id, a.ID)
			}
			switch world.AbilityKind(a.Kind) {
			case world.AbilityDamage, world.AbilityAoE, world.AbilityTaunt:
				if a.Range <= 0 {
					return fmt.Errorf("content: class %q ability %q: range must be > 0", id, a.ID)
				}
			case world.AbilityHeal:
				if a.Range < 0 {
					return fmt.Errorf("content: class %q ability %q: range must be >= 0", id, a.ID)
				}
			case world.AbilityBuff:
				if a.Effect == nil {
					return fmt.Errorf("content: class %q ability %q: a buff needs an effect", id, a.ID)
				}
			default:
				return fmt.Errorf("content: class %q ability %q: unknown kind %q", id, a.ID, a.Kind)
			}
			if a.ManaCost < 0 {
				return fmt.Errorf("content: class %q ability %q: manaCost must be >= 0", id, a.ID)
			}
			if a.Cooldown < 0 {
				return fmt.Errorf("content: class %q ability %q: cooldown must be >= 0", id, a.ID)
			}
			// Buffs and taunts do no damage or healing, so they need no power.
			needsPower := world.AbilityKind(a.Kind) != world.AbilityBuff && world.AbilityKind(a.Kind) != world.AbilityTaunt
			if a.Power <= 0 && needsPower {
				return fmt.Errorf("content: class %q ability %q: power must be > 0", id, a.ID)
			}
			if a.Effect != nil {
				if err := validateEffect(*a.Effect); err != nil {
					return fmt.Errorf("content: class %q ability %q: %w", id, a.ID, err)
				}
			}
		}
		for _, item := range cl.StartingItems {
			if _, ok := c.Items[item]; !ok {
				return fmt.Errorf("content: class %q: unknown starting item %q", id, item)
			}
		}
	}
	for i, s := range c.Zone.Spawns {
		if _, ok := c.Monsters[s.Monster]; !ok {
			return fmt.Errorf("content: zone1.json spawn #%d: unknown monster %q", i, s.Monster)
		}
	}
	npcs := make(map[string]bool, len(c.Zone.NPCs))
	for i, n := range c.Zone.NPCs {
		if n.ID == "" || n.Name == "" {
			return fmt.Errorf("content: zone1.json npc #%d: id and name are required", i)
		}
		if npcs[n.ID] {
			return fmt.Errorf("content: zone1.json: duplicate npc %q", n.ID)
		}
		npcs[n.ID] = true
	}
	for id, q := range c.Quests {
		if err := c.validateQuest(id, q, npcs); err != nil {
			return fmt.Errorf("content: quest %q: %w", id, err)
		}
	}
	return nil
}

func (c *Content) validateQuest(id string, q QuestTemplate, npcs map[string]bool) error {
	if q.Name == "" {
		return fmt.Errorf("name is required")
	}
	if !npcs[q.Giver] {
		return fmt.Errorf("unknown giver npc %q", q.Giver)
	}
	if q.MinLevel < 0 || q.Rewards.XP < 0 {
		return fmt.Errorf("minLevel and rewards.xp must be >= 0")
	}
	// Follow the "requires" chain: it must end, and never come back to a
	// quest already seen. A cycle (a needs b, b needs a) would make every
	// quest in it impossible to ever start.
	seen := map[string]bool{id: true}
	for prev := q.Requires; prev != ""; prev = c.Quests[prev].Requires {
		if _, ok := c.Quests[prev]; !ok {
			return fmt.Errorf("requires unknown quest %q", prev)
		}
		if seen[prev] {
			return fmt.Errorf("requires chain loops back to %q", prev)
		}
		seen[prev] = true
	}
	if len(q.Objectives) == 0 {
		return fmt.Errorf("needs at least one objective")
	}
	for i, o := range q.Objectives {
		if o.Count < 1 {
			return fmt.Errorf("objective #%d: count must be >= 1", i)
		}
		switch world.ObjectiveKind(o.Kind) {
		case world.ObjectiveKill:
			if _, ok := c.Monsters[o.Target]; !ok {
				return fmt.Errorf("objective #%d: unknown monster %q", i, o.Target)
			}
		case world.ObjectiveCollect:
			if _, ok := c.Items[o.Target]; !ok {
				return fmt.Errorf("objective #%d: unknown item %q", i, o.Target)
			}
		default:
			return fmt.Errorf("objective #%d: unknown kind %q", i, o.Kind)
		}
	}
	for _, item := range q.Rewards.Items {
		if _, ok := c.Items[item]; !ok {
			return fmt.Errorf("unknown reward item %q", item)
		}
	}
	return nil
}

func validateEffect(e EffectTemplate) error {
	if e.Duration <= 0 {
		return fmt.Errorf("effect duration must be > 0")
	}
	switch world.EffectKind(e.Kind) {
	case world.EffectSlow, world.EffectShield:
		if e.Magnitude <= 0 || e.Magnitude > 1 {
			return fmt.Errorf("%s magnitude must be in (0, 1]", e.Kind)
		}
	case world.EffectDoT:
		if e.Magnitude < 1 {
			return fmt.Errorf("dot magnitude (damage per tick) must be >= 1")
		}
	case world.EffectStun, world.EffectTaunt:
	default:
		return fmt.Errorf("unknown effect kind %q", e.Kind)
	}
	return nil
}

func validatePhases(phases []PhaseTemplate) error {
	previous := 1.0
	for i, p := range phases {
		if p.Name == "" {
			return fmt.Errorf("phase #%d: name is required", i)
		}
		// Strictly decreasing: out of order, a phase would never be reached.
		if p.BelowHP <= 0 || p.BelowHP >= previous {
			return fmt.Errorf("phase %q: belowHp must be > 0 and < %v", p.Name, previous)
		}
		previous = p.BelowHP
		if p.Speed < 0 || p.BiteDamage < 0 || p.BiteCooldown < 0 {
			return fmt.Errorf("phase %q: stats must be >= 0", p.Name)
		}
		for j, a := range p.Abilities {
			if err := validateMonsterAbility(a); err != nil {
				return fmt.Errorf("phase %q ability #%d: %w", p.Name, j, err)
			}
		}
	}
	return nil
}

func validateMonsterAbility(a MonsterAbilityTemplate) error {
	if a.ID == "" || a.Name == "" {
		return fmt.Errorf("id and name are required")
	}
	if a.Cooldown < 0 || a.Range <= 0 {
		return fmt.Errorf("%q: cooldown must be >= 0 and range > 0", a.ID)
	}
	if a.Target != "" && (a.Target != world.TargetRandom || a.Kind != world.MonsterSlam) {
		return fmt.Errorf("%q: target can only be %q, on a slam", a.ID, world.TargetRandom)
	}
	switch a.Kind {
	case world.MonsterHowl:
	case world.MonsterCharge:
		if a.MinRange < 0 || a.MinRange >= a.Range || a.Power < 0 {
			return fmt.Errorf("%q: charge needs 0 <= minRange < range and power >= 0", a.ID)
		}
	case world.MonsterSlam:
		if a.CastTime <= 0 || a.Radius <= 0 || a.Power <= 0 {
			return fmt.Errorf("%q: slam needs castTime, radius and power > 0", a.ID)
		}
	default:
		return fmt.Errorf("%q: unknown kind %q", a.ID, a.Kind)
	}
	if a.Effect != nil {
		if err := validateEffect(*a.Effect); err != nil {
			return fmt.Errorf("%q: %w", a.ID, err)
		}
	}
	return nil
}

func validateItem(it ItemTemplate) error {
	if it.Name == "" {
		return fmt.Errorf("name is required")
	}
	if it.Attack < 0 || it.BonusHP < 0 || it.BonusMana < 0 || it.Heal < 0 || it.RestoreMana < 0 {
		return fmt.Errorf("stats must be >= 0")
	}
	switch world.ItemSlot(it.Slot) {
	case world.SlotWeapon, world.SlotArmor, world.SlotTrinket:
		if it.Heal > 0 || it.RestoreMana > 0 {
			return fmt.Errorf("only consumables can heal or restore mana")
		}
	case world.SlotConsumable:
		if it.Heal == 0 && it.RestoreMana == 0 {
			return fmt.Errorf("a consumable must heal or restore mana")
		}
	case world.SlotQuest:
		if it.Attack > 0 || it.BonusHP > 0 || it.BonusMana > 0 || it.Heal > 0 || it.RestoreMana > 0 {
			return fmt.Errorf("quest items have no stats")
		}
	default:
		return fmt.Errorf("unknown slot %q", it.Slot)
	}
	return nil
}
