// Package storage keeps characters on disk, one JSON file each.
//
// Why files and not a database? A character is always read and written whole,
// by its key, and a few players save every 30 seconds. Files do that without a
// new dependency, and you can open them to see what was saved. The day we need
// queries ("top 10 players") or several servers, write another
// game.CharacterStore: nothing else has to change.
package storage

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"

	"realm/internal/game"
	"realm/internal/world"
)

// formatVersion changes when the file format changes in a way old code cannot
// read. Writing it from day one makes a future migration possible.
const formatVersion = 1

// record is the file format. It is separate from world.Character so that
// renaming a Go field can never silently break existing saves.
type record struct {
	Version    int               `json:"version"`
	Name       string            `json:"name"`
	Class      string            `json:"class"`
	XP         int               `json:"xp"`
	X          float64           `json:"x"`
	Y          float64           `json:"y"`
	HP         int               `json:"hp"`
	Mana       float64           `json:"mana"`
	Bag        []string          `json:"bag"`
	Equipment  map[string]string `json:"equipment"`
	Quests     map[string][]int  `json:"quests"`
	QuestsDone []string          `json:"questsDone"`
}

// Files is a game.CharacterStore writing to a directory.
type Files struct{ dir string }

// NewFiles creates the directory if needed.
func NewFiles(dir string) (*Files, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("storage: %w", err)
	}
	return &Files{dir: dir}, nil
}

// path builds a file name like "warrior_papa.json".
//
// The name comes from the network: "../../etc/passwd" is a name someone can
// type. PathEscape turns "/" into "%2F", so the file always stays inside dir.
func (f *Files) path(key game.CharacterKey) string {
	class := key.Class
	if class == "" {
		class = world.DefaultClass.ID
	}
	return filepath.Join(f.dir, url.PathEscape(class)+"_"+url.PathEscape(key.Name)+".json")
}

// Load reads a character. It returns false if it was never saved.
func (f *Files) Load(key game.CharacterKey) (world.Character, bool, error) {
	raw, err := os.ReadFile(f.path(key))
	if errors.Is(err, fs.ErrNotExist) {
		return world.Character{}, false, nil
	}
	if err != nil {
		return world.Character{}, false, fmt.Errorf("storage: %w", err)
	}
	var r record
	if err := json.Unmarshal(raw, &r); err != nil {
		return world.Character{}, false, fmt.Errorf("storage: %s: %w", f.path(key), err)
	}
	if r.Version != formatVersion {
		return world.Character{}, false, fmt.Errorf("storage: %s: unsupported version %d", f.path(key), r.Version)
	}
	c := world.Character{
		Name: r.Name, Class: r.Class, XP: r.XP, Pos: world.Vec2{X: r.X, Y: r.Y},
		HP: r.HP, Mana: r.Mana, Bag: r.Bag, Quests: r.Quests, QuestsDone: r.QuestsDone,
		Equipment: make(map[world.ItemSlot]string, len(r.Equipment)),
	}
	for slot, item := range r.Equipment {
		c.Equipment[world.ItemSlot(slot)] = item
	}
	return c, true, nil
}

// Save writes a character so that a crash can never leave half a file.
//
// Writing over the old file directly would first empty it: a power cut at that
// moment loses the character. Instead we write a temporary file, force it to
// the disk (Sync), then rename it over the old one. The file system does the
// rename in one step, so the file is always either the old save or the new one.
func (f *Files) Save(key game.CharacterKey, c world.Character) (err error) {
	r := record{
		Version: formatVersion,
		Name:    c.Name, Class: c.Class, XP: c.XP, X: c.Pos.X, Y: c.Pos.Y,
		HP: c.HP, Mana: c.Mana, Bag: c.Bag, Quests: c.Quests, QuestsDone: c.QuestsDone,
		Equipment: make(map[string]string, len(c.Equipment)),
	}
	for slot, item := range c.Equipment {
		r.Equipment[string(slot)] = item
	}
	raw, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return fmt.Errorf("storage: %w", err)
	}

	tmp, err := os.CreateTemp(f.dir, ".save-*")
	if err != nil {
		return fmt.Errorf("storage: %w", err)
	}
	defer os.Remove(tmp.Name()) // cleans up on failure; after the rename it finds nothing
	_, err = tmp.Write(raw)
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), f.path(key))
	}
	if err != nil {
		return fmt.Errorf("storage: %w", err)
	}
	return nil
}
