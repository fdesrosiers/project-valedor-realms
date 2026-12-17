package world

import (
	"errors"
	"math"
)

// ErrUnknownClass is returned when joining with a class ID that has not been registered.
var ErrUnknownClass = errors.New("world: unknown class")

// ClassStats describes the stats, growth and abilities of one player class.
// It comes from data files, not from code.
type ClassStats struct {
	ID            string
	Name          string
	BaseHP        int
	HPPerLevel    int
	BaseMana      int
	ManaPerLevel  int
	ManaRegen     float64
	Abilities     []Ability
	StartingItems []string // item IDs put in the bag on join
}

// DefaultClass is used when a client joins without picking a class (and by
// existing tests). Its HP values match the pre-class defaults.
var DefaultClass = ClassStats{
	ID:           "adventurer",
	Name:         "Adventurer",
	BaseHP:       PlayerMaxHP,
	HPPerLevel:   HPPerLevel,
	BaseMana:     100,
	ManaPerLevel: 10,
	ManaRegen:    5,
}

// AddClass registers a player class so players can join with it.
func (w *World) AddClass(c ClassStats) {
	w.classes[c.ID] = c
}

func (c ClassStats) maxHP(level int) int {
	return c.BaseHP + (level-1)*c.HPPerLevel
}

func (c ClassStats) maxMana(level int) int {
	return c.BaseMana + (level-1)*c.ManaPerLevel
}

func (w *World) regenerateMana(dt float64) {
	for _, p := range w.players {
		p.Mana = math.Min(p.Mana+p.class.ManaRegen*dt, float64(p.MaxMana))
	}
}
