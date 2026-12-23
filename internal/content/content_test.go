package content

import (
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

const validMonsters = `{
  "wolf": {"name": "Wolf", "maxHp": 50, "speed": 4, "biteDamage": 8,
           "biteRange": 1.2, "biteCooldown": 2, "leashRadius": 8,
           "xp": 25, "respawnDelay": 10}
}`

const validClasses = `{
  "warrior": {"name": "Warrior", "baseHp": 120, "hpPerLevel": 12,
              "baseMana": 50, "manaPerLevel": 5, "manaRegen": 2.0,
              "abilities": [{"id": "heroic_strike", "name": "Heroic Strike",
                             "kind": "damage", "manaCost": 15, "cooldown": 4.0,
                             "range": 1.5, "power": 25}]},
  "mage":    {"name": "Mage", "baseHp": 80, "hpPerLevel": 8,
              "baseMana": 150, "manaPerLevel": 15, "manaRegen": 5.0,
              "abilities": [{"id": "fireball", "name": "Fireball",
                             "kind": "damage", "manaCost": 25, "cooldown": 2.5,
                             "range": 7.0, "power": 28}]}
}`

const validItems = `{
  "potion": {"name": "Healing Potion", "slot": "consumable", "heal": 40},
  "sword":  {"name": "Rusty Sword", "slot": "weapon", "attack": 3}
}`

const validZone = `{"map": "maps/test.txt", "start": {"x": 1.5, "y": 1.5},
  "spawns": [{"monster": "wolf", "x": 36.5, "y": 32.5}],
  "npcs": [{"id": "elder", "name": "Elder Maren", "x": 30.5, "y": 30.5}]}`

const validQuests = `{
  "cull": {"name": "Thinning the Pack", "giver": "elder", "description": "Slay wolves.",
           "objectives": [{"kind": "kill", "target": "wolf", "count": 5}],
           "rewards": {"xp": 100, "items": ["potion"]}},
  "loot": {"name": "Sword Hunt", "giver": "elder", "requires": "cull", "minLevel": 2,
           "objectives": [{"kind": "collect", "target": "sword", "count": 1}],
           "rewards": {"xp": 50}}
}`

func validFiles() fstest.MapFS {
	return fstest.MapFS{
		"monsters.json": {Data: []byte(validMonsters)},
		"classes.json":  {Data: []byte(validClasses)},
		"items.json":    {Data: []byte(validItems)},
		"zone1.json":    {Data: []byte(validZone)},
		"quests.json":   {Data: []byte(validQuests)},
		"tiles.json":    {Data: []byte(testTiles)},
		"maps/test.txt": {Data: []byte(strings.Repeat(strings.Repeat(".", 40)+"\n", 40))},
	}
}

func TestLoad_ValidFiles_ReturnsMonstersClassesAndSpawns(t *testing.T) {
	// Arrange
	fsys := validFiles()

	// Act
	c, err := Load(fsys)

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if c.Monsters["wolf"].MaxHP != 50 {
		t.Errorf("wolf maxHp = %d, want 50", c.Monsters["wolf"].MaxHP)
	}
	if c.Classes["mage"].BaseMana != 150 {
		t.Errorf("mage baseMana = %d, want 150", c.Classes["mage"].BaseMana)
	}
	if len(c.Classes["mage"].Abilities) != 1 || c.Classes["mage"].Abilities[0].ID != "fireball" {
		t.Errorf("mage abilities = %+v, want [fireball]", c.Classes["mage"].Abilities)
	}
	if len(c.Zone.Spawns) != 1 || c.Zone.Spawns[0].X != 36.5 {
		t.Errorf("spawns = %+v", c.Zone.Spawns)
	}
}

func TestLoad_SpawnOfUnknownMonster_ReturnsError(t *testing.T) {
	// Arrange
	fsys := validFiles()
	fsys["zone1.json"] = &fstest.MapFile{
		Data: []byte(`{"spawns": [{"monster": "dragon", "x": 1.5, "y": 1.5}]}`),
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
	fsys := validFiles()
	fsys["monsters.json"] = &fstest.MapFile{
		Data: []byte(`{"ghost": {"name": "Ghost", "speed": 3}}`),
	}

	// Act
	_, err := Load(fsys)

	// Assert
	if err == nil || !strings.Contains(err.Error(), "maxHp") {
		t.Errorf("err = %v, want an error about maxHp", err)
	}
}

func TestLoad_ClassWithoutHP_ReturnsError(t *testing.T) {
	// Arrange
	fsys := validFiles()
	fsys["classes.json"] = &fstest.MapFile{
		Data: []byte(`{"rogue": {"name": "Rogue", "baseMana": 40}}`),
	}

	// Act
	_, err := Load(fsys)

	// Assert
	if err == nil || !strings.Contains(err.Error(), "rogue") {
		t.Errorf("err = %v, want an error mentioning rogue", err)
	}
}

func TestLoad_ClassWithNegativeStats_ReturnsError(t *testing.T) {
	cases := []struct {
		name string
		json string
		want string
	}{
		{
			name: "negative hpPerLevel",
			json: `{"rogue": {"name": "Rogue", "baseHp": 90, "hpPerLevel": -1}}`,
			want: "hpPerLevel",
		},
		{
			name: "negative baseMana",
			json: `{"rogue": {"name": "Rogue", "baseHp": 90, "baseMana": -10}}`,
			want: "baseMana",
		},
		{
			name: "negative manaPerLevel",
			json: `{"rogue": {"name": "Rogue", "baseHp": 90, "manaPerLevel": -2}}`,
			want: "manaPerLevel",
		},
		{
			name: "negative manaRegen",
			json: `{"rogue": {"name": "Rogue", "baseHp": 90, "manaRegen": -0.5}}`,
			want: "manaRegen",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			fsys := validFiles()
			fsys["classes.json"] = &fstest.MapFile{Data: []byte(tc.json)}

			// Act
			_, err := Load(fsys)

			// Assert
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want an error mentioning %s", err, tc.want)
			}
		})
	}
}

func TestLoad_InvalidAbility_ReturnsError(t *testing.T) {
	cases := []struct {
		name string
		json string
		want string
	}{
		{
			name: "unknown kind",
			json: `{"mage": {"name": "Mage", "baseHp": 80, "abilities": [{"id": "blink", "name": "Blink", "kind": "teleport", "power": 10}]}}`,
			want: "unknown kind",
		},
		{
			name: "damage without range",
			json: `{"mage": {"name": "Mage", "baseHp": 80, "abilities": [{"id": "fireball", "name": "Fireball", "kind": "damage", "range": 0, "power": 10}]}}`,
			want: "range",
		},
		{
			name: "duplicate ability id",
			json: `{"mage": {"name": "Mage", "baseHp": 80, "abilities": [
				{"id": "fireball", "name": "Fireball", "kind": "damage", "range": 5, "power": 10},
				{"id": "fireball", "name": "Fireball 2", "kind": "damage", "range": 5, "power": 20}
			]}}`,
			want: "duplicate",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			fsys := validFiles()
			fsys["classes.json"] = &fstest.MapFile{Data: []byte(tc.json)}

			// Act
			_, err := Load(fsys)

			// Assert
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want an error mentioning %s", err, tc.want)
			}
		})
	}
}

func TestLoad_MissingFile_ReturnsError(t *testing.T) {
	// Arrange
	fsys := validFiles()
	delete(fsys, "zone1.json")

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

func TestLoad_RealContentDir_IsValid(t *testing.T) {
	// Act
	c, err := Load(os.DirFS("../../content"))

	// Assert
	if err != nil {
		t.Fatalf("real content directory failed to load: %v", err)
	}
	for _, classID := range []string{"warrior", "mage"} {
		cl, ok := c.Classes[classID]
		if !ok || len(cl.Abilities) == 0 {
			t.Errorf("class %q = %+v, want defined with abilities", classID, cl)
		}
	}
}

func TestLoad_InvalidNewContent_ReturnsError(t *testing.T) {
	const wolf = `"name": "Wolf", "maxHp": 50, "speed": 4`
	cases := []struct {
		name string
		file string
		json string
		want string
	}{
		{
			name: "loot of unknown item",
			file: "monsters.json",
			json: `{"wolf": {` + wolf + `, "loot": [{"item": "excalibur", "chance": 0.5}]}}`,
			want: "unknown item",
		},
		{
			name: "loot chance above 1",
			file: "monsters.json",
			json: `{"wolf": {` + wolf + `, "loot": [{"item": "potion", "chance": 1.5}]}}`,
			want: "chance",
		},
		{
			name: "unknown monster ability kind",
			file: "monsters.json",
			json: `{"wolf": {` + wolf + `, "abilities": [{"id": "fly", "name": "Fly", "kind": "fly", "range": 5}]}}`,
			want: "unknown kind",
		},
		{
			name: "charge with minRange >= range",
			file: "monsters.json",
			json: `{"wolf": {` + wolf + `, "abilities": [{"id": "c", "name": "Charge", "kind": "charge", "range": 3, "minRange": 5}]}}`,
			want: "minRange",
		},
		{
			name: "slam without castTime",
			file: "monsters.json",
			json: `{"wolf": {` + wolf + `, "abilities": [{"id": "s", "name": "Slam", "kind": "slam", "range": 3, "radius": 2, "power": 5}]}}`,
			want: "castTime",
		},
		{
			name: "random target on a howl",
			file: "monsters.json",
			json: `{"wolf": {` + wolf + `, "abilities": [{"id": "h", "name": "Howl", "kind": "howl", "range": 3, "target": "random"}]}}`,
			want: "target",
		},
		{
			name: "phases in the wrong order",
			file: "monsters.json",
			json: `{"wolf": {` + wolf + `, "phases": [{"name": "A", "belowHp": 0.3}, {"name": "B", "belowHp": 0.6}]}}`,
			want: "belowHp",
		},
		{
			name: "invalid ability inside a phase",
			file: "monsters.json",
			json: `{"wolf": {` + wolf + `, "phases": [{"name": "A", "belowHp": 0.3, "abilities": [{"id": "s", "name": "Slam", "kind": "slam", "range": 3}]}]}}`,
			want: "castTime",
		},
		{
			name: "taunt without range",
			file: "classes.json",
			json: `{"mage": {"name": "Mage", "baseHp": 80, "abilities": [{"id": "t", "name": "Taunt", "kind": "taunt"}]}}`,
			want: "range",
		},
		{
			name: "slow magnitude above 1",
			file: "classes.json",
			json: `{"mage": {"name": "Mage", "baseHp": 80, "abilities": [{"id": "nova", "name": "Nova", "kind": "aoe", "range": 3, "power": 5,
				"effect": {"kind": "slow", "duration": 4, "magnitude": 2}}]}}`,
			want: "magnitude",
		},
		{
			name: "buff without effect",
			file: "classes.json",
			json: `{"warrior": {"name": "Warrior", "baseHp": 120, "abilities": [{"id": "wall", "name": "Wall", "kind": "buff"}]}}`,
			want: "needs an effect",
		},
		{
			name: "unknown starting item",
			file: "classes.json",
			json: `{"warrior": {"name": "Warrior", "baseHp": 120, "startingItems": ["excalibur"]}}`,
			want: "starting item",
		},
		{
			name: "item with unknown slot",
			file: "items.json",
			json: `{"hat": {"name": "Hat", "slot": "head"}}`,
			want: "unknown slot",
		},
		{
			name: "consumable that does nothing",
			file: "items.json",
			json: `{"water": {"name": "Water", "slot": "consumable"}}`,
			want: "must heal or restore mana",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			fsys := validFiles()
			fsys[tc.file] = &fstest.MapFile{Data: []byte(tc.json)}

			// Act
			_, err := Load(fsys)

			// Assert
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want an error mentioning %q", err, tc.want)
			}
		})
	}
}

func TestQuest_ConvertsTemplateWithDisplayNames(t *testing.T) {
	// Arrange
	c, err := Load(validFiles())
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	// Act
	cull, loot := c.Quest("cull"), c.Quest("loot")

	// Assert
	if cull.Giver != "elder" || cull.RewardXP != 100 || len(cull.RewardItems) != 1 || cull.Objectives[0].Name != "Wolf" {
		t.Errorf("cull = %+v", cull)
	}
	if loot.Requires != "cull" || loot.MinLevel != 2 || loot.Objectives[0].Name != "Rusty Sword" {
		t.Errorf("loot = %+v", loot)
	}
	if len(c.Zone.NPCs) != 1 || c.Zone.NPCs[0].Name != "Elder Maren" {
		t.Errorf("npcs = %+v", c.Zone.NPCs)
	}
}

func TestLoad_InvalidQuest_ReturnsError(t *testing.T) {
	const kill = `"objectives": [{"kind": "kill", "target": "wolf", "count": 1}]`
	cases := []struct {
		name string
		json string
		want string
	}{
		{"unknown giver", `{"q": {"name": "Q", "giver": "nobody", ` + kill + `}}`, "unknown giver"},
		{"unknown monster", `{"q": {"name": "Q", "giver": "elder", "objectives": [{"kind": "kill", "target": "dragon", "count": 1}]}}`, "unknown monster"},
		{"unknown item", `{"q": {"name": "Q", "giver": "elder", "objectives": [{"kind": "collect", "target": "grail", "count": 1}]}}`, "unknown item"},
		{"unknown objective kind", `{"q": {"name": "Q", "giver": "elder", "objectives": [{"kind": "escort", "target": "wolf", "count": 1}]}}`, "unknown kind"},
		{"zero count", `{"q": {"name": "Q", "giver": "elder", "objectives": [{"kind": "kill", "target": "wolf", "count": 0}]}}`, "count"},
		{"no objective", `{"q": {"name": "Q", "giver": "elder"}}`, "at least one objective"},
		{"unknown reward", `{"q": {"name": "Q", "giver": "elder", ` + kill + `, "rewards": {"items": ["grail"]}}}`, "reward item"},
		{"unknown prerequisite", `{"q": {"name": "Q", "giver": "elder", "requires": "ghost", ` + kill + `}}`, "unknown quest"},
		{"prerequisite cycle", `{
			"a": {"name": "A", "giver": "elder", "requires": "b", ` + kill + `},
			"b": {"name": "B", "giver": "elder", "requires": "a", ` + kill + `}}`, "loops"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			fsys := validFiles()
			fsys["quests.json"] = &fstest.MapFile{Data: []byte(tc.json)}

			// Act
			_, err := Load(fsys)

			// Assert
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want an error mentioning %q", err, tc.want)
			}
		})
	}
}

func TestLoad_QuestItemWithStats_ReturnsError(t *testing.T) {
	// Arrange
	fsys := validFiles()
	fsys["items.json"] = &fstest.MapFile{Data: []byte(`{
		"potion": {"name": "Potion", "slot": "consumable", "heal": 40},
		"sword":  {"name": "Sword", "slot": "weapon", "attack": 3},
		"pelt":   {"name": "Pelt", "slot": "quest", "bonusHp": 5}}`)}

	// Act
	_, err := Load(fsys)

	// Assert
	if err == nil || !strings.Contains(err.Error(), "no stats") {
		t.Errorf("err = %v, want an error about quest items having no stats", err)
	}
}
