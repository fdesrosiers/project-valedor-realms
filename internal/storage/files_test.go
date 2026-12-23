package storage

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"realm/internal/game"
	"realm/internal/world"
)

var papa = game.CharacterKey{Name: "papa", Class: "warrior"}

func newFiles(t *testing.T) *Files {
	t.Helper()
	f, err := NewFiles(filepath.Join(t.TempDir(), "saves"))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestFiles_SaveThenLoad_ReturnsTheSameCharacter(t *testing.T) {
	// Arrange
	f := newFiles(t)
	want := world.Character{
		Name: "Papa", Class: "warrior", XP: 260, Pos: world.Vec2{X: 6.5, Y: 1.5}, HP: 42, Mana: 7.25,
		Bag:        []string{"sword", "potion"},
		Equipment:  map[world.ItemSlot]string{world.SlotArmor: "vest"},
		Quests:     map[string][]int{"cull": {3, 1}},
		QuestsDone: []string{"intro"},
	}

	// Act: save twice, the second one replaces the first
	if err := f.Save(papa, world.Character{XP: 1}); err != nil {
		t.Fatal(err)
	}
	if err := f.Save(papa, want); err != nil {
		t.Fatal(err)
	}
	got, found, err := f.Load(papa)

	// Assert
	if err != nil || !found {
		t.Fatalf("found = %v, err = %v", found, err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	if entries, _ := os.ReadDir(f.dir); len(entries) != 1 {
		t.Errorf("%d files, want 1 (no temporary file left)", len(entries))
	}
}

func TestFiles_LoadUnknown_IsNotAnError(t *testing.T) {
	// Act
	_, found, err := newFiles(t).Load(papa)

	// Assert
	if found || err != nil {
		t.Errorf("found = %v, err = %v, want false, nil", found, err)
	}
}

func TestFiles_LoadUnreadable_ReturnsError(t *testing.T) {
	cases := map[string]string{
		"damaged":         `{"version": 1, "xp": 2`,
		"unknown version": `{"version": 99}`,
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			// Arrange
			f := newFiles(t)
			if err := os.WriteFile(f.path(papa), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}

			// Act
			_, _, err := f.Load(papa)

			// Assert
			if err == nil {
				t.Error("want an error")
			}
		})
	}
}

func TestFiles_HostileNames_StayInsideTheDirectory(t *testing.T) {
	names := []string{"../../evil", "/etc/passwd", "..", `a\b`, strings.Repeat("😀", game.MaxNameLength)}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			// Arrange
			f := newFiles(t)
			key := game.CharacterKey{Name: name, Class: "warrior"}

			// Act
			err := f.Save(key, world.Character{XP: 5})

			// Assert
			if err != nil {
				t.Fatal(err)
			}
			if filepath.Dir(f.path(key)) != f.dir {
				t.Errorf("path %q is outside %q", f.path(key), f.dir)
			}
			if c, found, _ := f.Load(key); !found || c.XP != 5 {
				t.Errorf("found = %v, character = %+v", found, c)
			}
		})
	}
}
