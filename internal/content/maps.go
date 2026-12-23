package content

import (
	"fmt"
	"io/fs"
	"strings"

	"realm/internal/world"
)

// loadMap reads a map: a text file with one character per tile. You can edit it
// in any text editor; tiles.json says what each character means.
func loadMap(fsys fs.FS, name string, tiles map[string]TileTemplate) (*world.Grid, error) {
	if name == "" {
		return nil, fmt.Errorf("content: zone1.json: map is required")
	}
	legend := make(world.Legend, len(tiles))
	for char, t := range tiles {
		if len(char) != 1 || t.Name == "" {
			return nil, fmt.Errorf("content: tiles.json: %q must be one plain character, with a name", char)
		}
		legend[char[0]] = world.TileKind{Name: t.Name, Blocked: t.Blocked}
	}
	raw, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, fmt.Errorf("content: %w", err)
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n") // edited on Windows
	grid, err := world.NewGrid(strings.Split(strings.TrimRight(text, "\n"), "\n"), legend)
	if err != nil {
		return nil, fmt.Errorf("content: %s: %w", name, err)
	}
	return grid, nil
}

// validatePlaces checks that players can walk from the start to every monster
// and NPC. One tree too many could otherwise lock a quest away, and nobody
// would notice before playing that quest.
func (c *Content) validatePlaces() error {
	start := world.Tile{X: int(c.Zone.Start.X), Y: int(c.Zone.Start.Y)}
	if c.Grid.IsBlocked(start.X, start.Y) {
		return fmt.Errorf("content: zone1.json: the start (%v, %v) is on a blocked tile", c.Zone.Start.X, c.Zone.Start.Y)
	}
	reachable := func(what string, x, y float64) error {
		to := world.Tile{X: int(x), Y: int(y)}
		if c.Grid.IsBlocked(to.X, to.Y) {
			return fmt.Errorf("content: zone1.json: %s at (%v, %v) is on a blocked tile", what, x, y)
		}
		if _, ok := c.Grid.FindPath(start, to, c.Grid.Width*c.Grid.Height); !ok {
			return fmt.Errorf("content: zone1.json: %s at (%v, %v) cannot be reached from the start", what, x, y)
		}
		return nil
	}
	for _, s := range c.Zone.Spawns {
		if err := reachable(s.Monster, s.X, s.Y); err != nil {
			return err
		}
	}
	for _, n := range c.Zone.NPCs {
		if err := reachable(n.Name, n.X, n.Y); err != nil {
			return err
		}
	}
	for _, r := range c.Zone.Regions {
		if r.Name == "" || r.Width <= 0 || r.Height <= 0 {
			return fmt.Errorf("content: zone1.json: region %q needs a name, width and height", r.ID)
		}
	}
	return nil
}
