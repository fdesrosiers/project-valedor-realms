// Package content loads game data (monsters, zones) from JSON files.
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
	Zone     Zone
}

// Load reads monsters.json and zone1.json from fsys and validates them.
// Taking an fs.FS (not a path) lets tests use an in-memory file system.
func Load(fsys fs.FS) (*Content, error) {
	c := &Content{}
	if err := readJSON(fsys, "monsters.json", &c.Monsters); err != nil {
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
	for i, s := range c.Zone.Spawns {
		if _, ok := c.Monsters[s.Monster]; !ok {
			return fmt.Errorf("content: zone1.json spawn #%d: unknown monster %q", i, s.Monster)
		}
	}
	return nil
}
