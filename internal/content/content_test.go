package content

import (
	"strings"
	"testing"
	"testing/fstest"
)

const validMonsters = `{
  "wolf": {"name": "Wolf", "maxHp": 50, "speed": 4, "biteDamage": 8,
           "biteRange": 1.2, "biteCooldown": 2, "leashRadius": 8,
           "xp": 25, "respawnDelay": 10}
}`

func TestLoad_ValidFiles_ReturnsMonstersAndSpawns(t *testing.T) {
	// Arrange
	fsys := fstest.MapFS{
		"monsters.json": {Data: []byte(validMonsters)},
		"zone1.json":    {Data: []byte(`{"spawns": [{"monster": "wolf", "x": 36.5, "y": 32.5}]}`)},
	}

	// Act
	c, err := Load(fsys)

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if c.Monsters["wolf"].MaxHP != 50 {
		t.Errorf("wolf maxHp = %d, want 50", c.Monsters["wolf"].MaxHP)
	}
	if len(c.Zone.Spawns) != 1 || c.Zone.Spawns[0].X != 36.5 {
		t.Errorf("spawns = %+v", c.Zone.Spawns)
	}
}

func TestLoad_SpawnOfUnknownMonster_ReturnsError(t *testing.T) {
	// Arrange
	fsys := fstest.MapFS{
		"monsters.json": {Data: []byte(validMonsters)},
		"zone1.json":    {Data: []byte(`{"spawns": [{"monster": "dragon", "x": 1.5, "y": 1.5}]}`)},
	}

	// Act
	_, err := Load(fsys)

	// Assert
	if err == nil || !strings.Contains(err.Error(), "dragon") {
		t.Errorf("err = %v, want an error mentioning dragon", err)
	}
}

func TestLoad_MonsterWithoutHP_ReturnsError(t *testing.T) {
	// Arrange
	fsys := fstest.MapFS{
		"monsters.json": {Data: []byte(`{"ghost": {"name": "Ghost", "speed": 3}}`)},
		"zone1.json":    {Data: []byte(`{"spawns": []}`)},
	}

	// Act
	_, err := Load(fsys)

	// Assert
	if err == nil || !strings.Contains(err.Error(), "maxHp") {
		t.Errorf("err = %v, want an error about maxHp", err)
	}
}

func TestLoad_MissingFile_ReturnsError(t *testing.T) {
	// Arrange
	fsys := fstest.MapFS{
		"monsters.json": {Data: []byte(validMonsters)},
	}

	// Act
	_, err := Load(fsys)

	// Assert
	if err == nil || !strings.Contains(err.Error(), "zone1.json") {
		t.Errorf("err = %v, want an error about zone1.json", err)
	}
}

func TestStats_CopiesTemplateAndKind(t *testing.T) {
	// Arrange
	tpl := MonsterTemplate{Name: "Wolf", MaxHP: 50, Speed: 4, BiteDamage: 8, XP: 25}

	// Act
	stats := tpl.Stats("wolf")

	// Assert
	if stats.Kind != "wolf" || stats.Name != "Wolf" || stats.MaxHP != 50 || stats.BiteDamage != 8 || stats.XP != 25 {
		t.Errorf("stats = %+v", stats)
	}
}
