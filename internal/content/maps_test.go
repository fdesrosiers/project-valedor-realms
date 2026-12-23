package content

import (
	"strings"
	"testing"
	"testing/fstest"
)

const testTiles = `{".": {"name": "grass"}, "T": {"name": "tree", "blocked": true}}`

// loadWithMap loads valid content with a small map: start at (1, 1), and a
// wolf at (5, 1).
func loadWithMap(rows ...string) (*Content, error) {
	fsys := validFiles()
	fsys["maps/test.txt"] = &fstest.MapFile{Data: []byte(strings.Join(rows, "\n") + "\n")}
	fsys["zone1.json"] = &fstest.MapFile{Data: []byte(`{"map": "maps/test.txt", "start": {"x": 1.5, "y": 1.5},
		"spawns": [{"monster": "wolf", "x": 5.5, "y": 1.5}],
		"npcs": [{"id": "elder", "name": "Elder Maren", "x": 1.5, "y": 1.5}]}`)}
	return Load(fsys)
}

func TestLoadMap_BuildsTheGridFromTheLegend(t *testing.T) {
	// Act
	c, err := loadWithMap(
		"TTTTTTT",
		"T.....T",
		"TTTTTTT")

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if c.Grid.Width != 7 || c.Grid.Height != 3 || !c.Grid.IsBlocked(0, 1) || c.Grid.IsBlocked(1, 1) {
		t.Errorf("grid = %+v", c.Grid)
	}
}

func TestLoadMap_WindowsLineEndings(t *testing.T) {
	if _, err := loadWithMap("TTTTTTT\r", "T.....T\r", "TTTTTTT\r"); err != nil {
		t.Error(err)
	}
}

func TestLoadMap_Mistakes_SayWhereTheyAre(t *testing.T) {
	cases := []struct {
		name string
		rows []string
		want string
	}{
		{"short line", []string{"TTTTTTT", "T....T", "TTTTTTT"}, "line 2"},
		{"unknown character", []string{"TTTTTTT", "T..?..T", "TTTTTTT"}, "line 2, column 4"},
		{"start in a tree", []string{"TTTTTTT", "TT....T", "TTTTTTT"}, "start"},
		{"wolf in a tree", []string{"TTTTTTT", "T....TT", "TTTTTTT"}, "wolf at (5.5, 1.5) is on a blocked tile"},
		{"wolf behind trees", []string{"TTTTTTT", "T..T..T", "TTTTTTT"}, "wolf at (5.5, 1.5) cannot be reached"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			_, err := loadWithMap(tc.rows...)

			// Assert
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want an error mentioning %q", err, tc.want)
			}
		})
	}
}
