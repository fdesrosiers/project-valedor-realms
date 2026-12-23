package world

import "fmt"

// Tile is an integer tile coordinate.
type Tile struct {
	X, Y int
}

// TileKind is what one character of a map means.
type TileKind struct {
	Name    string // "tree", "water"...: clients choose how to draw it
	Blocked bool   // nobody can walk on it
}

// Legend gives the meaning of each character of a map.
type Legend map[byte]TileKind

// Grid is the terrain of a zone. The simulation only cares about what blocks;
// the characters and their legend are kept so clients can draw the map.
type Grid struct {
	Width, Height int
	Rows          []string // one string per row, one character per tile
	Legend        Legend
	blocked       []bool // computed once from the two above, for speed
}

// asciiLegend is for tests and tiny hand-made maps.
var asciiLegend = Legend{'#': {Name: "wall", Blocked: true}, '.': {Name: "floor"}}

// ParseGrid builds a grid from ASCII rows: '#' = wall, '.' = floor.
func ParseGrid(rows []string) (*Grid, error) { return NewGrid(rows, asciiLegend) }

// NewGrid builds a grid from rows of characters explained by a legend. Every
// mistake is reported with its position: these files are edited by hand.
func NewGrid(rows []string, legend Legend) (*Grid, error) {
	if len(rows) == 0 || len(rows[0]) == 0 {
		return nil, fmt.Errorf("grid: the map is empty")
	}
	w := len(rows[0])
	g := &Grid{Width: w, Height: len(rows), Rows: rows, Legend: legend, blocked: make([]bool, w*len(rows))}
	for y, row := range rows {
		if len(row) != w {
			return nil, fmt.Errorf("grid: line %d has %d characters, want %d like the first line", y+1, len(row), w)
		}
		for x := range w {
			kind, ok := legend[row[x]]
			if !ok {
				return nil, fmt.Errorf("grid: line %d, column %d: %q is not in the legend", y+1, x+1, row[x])
			}
			g.blocked[y*w+x] = kind.Blocked
		}
	}
	return g, nil
}

// IsBlocked reports whether a tile is a wall. Out-of-bounds counts as blocked.
func (g *Grid) IsBlocked(x, y int) bool {
	if x < 0 || y < 0 || x >= g.Width || y >= g.Height {
		return true
	}
	return g.blocked[y*g.Width+x]
}

// Region is a named part of the map ("Greywood"). When regions overlap, the
// first one in the list wins, so small places go before the big ones around them.
type Region struct {
	ID       string
	Name     string
	Subtitle string
	Pos      Vec2 // top-left corner
	Size     Vec2
}

// DefaultZone is a 64x64 test map: border walls plus 2x2 pillars. The real map
// is in content/maps.
func DefaultZone() *Grid {
	const size = 64
	rows := make([]string, size)
	for y := range rows {
		row := make([]byte, size)
		for x := range row {
			border := x == 0 || y == 0 || x == size-1 || y == size-1
			pillar := (x%8 == 4 || x%8 == 5) && (y%8 == 4 || y%8 == 5)
			row[x] = '.'
			if border || pillar {
				row[x] = '#'
			}
		}
		rows[y] = string(row)
	}
	g, err := ParseGrid(rows)
	if err != nil {
		panic(err) // built just above: can only be a bug here
	}
	return g
}

// DefaultSpawn is a walkable point in DefaultZone.
var DefaultSpawn = Vec2{32.5, 32.5}
