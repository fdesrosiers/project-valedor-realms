// Package content loads game data (monsters, classes, zones) from JSON files.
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
	Name         string  `json:"name"`
	MaxHP        int     `json:"maxHp"`
	Speed        float64 `json:"speed"`
	BiteDamage   int     `json:"biteDamage"`
	BiteRange    float64 `json:"biteRange"`
	BiteCooldown float64 `json:"biteCooldown"`
	LeashRadius  float64 `json:"leashRadius"`
	XP           int     `json:"xp"`
	RespawnDelay float64 `json:"respawnDelay"`
}

// AbilityTemplate describes one class ability, as written in classes.json.
type AbilityTemplate struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Kind     string  `json:"kind"` // "damage", "aoe", "heal"
	ManaCost int     `json:"manaCost"`
	Cooldown float64 `json:"cooldown"`
	Range    float64 `json:"range"`
	Power    int     `json:"power"`
}

// ClassTemplate describes one player class, as written in classes.json.
type ClassTemplate struct {
	Name         string            `json:"name"`
	BaseHP       int               `json:"baseHp"`
	HPPerLevel   int               `json:"hpPerLevel"`
	BaseMana     int               `json:"baseMana"`
	ManaPerLevel int               `json:"manaPerLevel"`
	ManaRegen    float64           `json:"manaRegen"`
	Abilities    []AbilityTemplate `json:"abilities"`
}

// Spawn is one monster placement in a zone.
type Spawn struct {
	Monster string  `json:"monster"` // key in monsters.json
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
}

// Zone is the content of one zone file.
type Zone struct {
	Spawns []Spawn `json:"spawns"`
}

// Content is everything loaded at startup.
type Content struct {
	Monsters map[string]MonsterTemplate // key = monster kind, e.g. "wolf"
	Classes  map[string]ClassTemplate   // key = class id, e.g. "warrior"
	Zone     Zone
}

// Load reads monsters.json, classes.json and zone1.json from fsys and validates them.
// Taking an fs.FS (not a path) lets tests use an in-memory file system.
func Load(fsys fs.FS) (*Content, error) {
	c := &Content{}
	if err := readJSON(fsys, "monsters.json", &c.Monsters); err != nil {
		return nil, err
	}
	if err := readJSON(fsys, "classes.json", &c.Classes); err != nil {
		return nil, err
	}
	if err := readJSON(fsys, "zone1.json", &c.Zone); err != nil {
		return nil, err
	}
	if err := c.validate(); err != nil {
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
		}
	}
	return world.ClassStats{
		ID:           id,
		Name:         t.Name,
		BaseHP:       t.BaseHP,
		HPPerLevel:   t.HPPerLevel,
		BaseMana:     t.BaseMana,
		ManaPerLevel: t.ManaPerLevel,
		ManaRegen:    t.ManaRegen,
		Abilities:    abilities,
	}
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
			case world.AbilityDamage, world.AbilityAoE:
				if a.Range <= 0 {
					return fmt.Errorf("content: class %q ability %q: range must be > 0", id, a.ID)
				}
			case world.AbilityHeal:
				if a.Range < 0 {
					return fmt.Errorf("content: class %q ability %q: range must be >= 0", id, a.ID)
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
			if a.Power <= 0 {
				return fmt.Errorf("content: class %q ability %q: power must be > 0", id, a.ID)
			}
		}
	}
	for i, s := range c.Zone.Spawns {
		if _, ok := c.Monsters[s.Monster]; !ok {
			return fmt.Errorf("content: zone1.json spawn #%d: unknown monster %q", i, s.Monster)
		}
	}
	return nil
}
