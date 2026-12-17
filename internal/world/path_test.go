package world

import (
	"reflect"
	"testing"
)

func mustGrid(t *testing.T, rows ...string) *Grid {
	t.Helper()
	g, err := ParseGrid(rows)
	if err != nil {
		t.Fatalf("parse grid: %v", err)
	}
	return g
}

// assertWalkable checks a path is made of free tiles, each one step (8
// directions) from the previous, and ends on the goal.
func assertWalkable(t *testing.T, g *Grid, from, to Tile, path []Tile) {
	t.Helper()
	prev := from
	for i, tl := range path {
		if g.IsBlocked(tl.X, tl.Y) {
			t.Fatalf("path[%d] = %v is a wall", i, tl)
		}
		dx, dy := tl.X-prev.X, tl.Y-prev.Y
		if dx < -1 || dx > 1 || dy < -1 || dy > 1 || (dx == 0 && dy == 0) {
			t.Fatalf("path[%d] = %v is not adjacent to %v", i, tl, prev)
		}
		prev = tl
	}
	if prev != to {
		t.Fatalf("path ends at %v, want %v", prev, to)
	}
}

func TestFindPath_OpenGrid_GoesStraight(t *testing.T) {
	// Arrange
	g := mustGrid(t,
		"#######",
		"#.....#",
		"#######")

	// Act
	path, ok := g.FindPath(Tile{1, 1}, Tile{5, 1}, 100)

	// Assert
	if !ok {
		t.Fatal("no path found")
	}
	want := []Tile{{2, 1}, {3, 1}, {4, 1}, {5, 1}}
	if !reflect.DeepEqual(path, want) {
		t.Errorf("path = %v, want %v", path, want)
	}
}

func TestFindPath_SameTile_ReturnsEmptyPath(t *testing.T) {
	// Arrange
	g := mustGrid(t, "###", "#.#", "###")

	// Act
	path, ok := g.FindPath(Tile{1, 1}, Tile{1, 1}, 100)

	// Assert
	if !ok || len(path) != 0 {
		t.Errorf("path = %v, ok = %v, want empty and ok", path, ok)
	}
}

func TestFindPath_WallInTheWay_GoesAround(t *testing.T) {
	// Arrange: the only way from left to right is the bottom row
	g := mustGrid(t,
		"#########",
		"#...#...#",
		"#...#...#",
		"#.......#",
		"#########")
	from, to := Tile{1, 1}, Tile{7, 1}

	// Act
	path, ok := g.FindPath(from, to, 100)

	// Assert
	if !ok {
		t.Fatal("no path found")
	}
	assertWalkable(t, g, from, to, path)
}

func TestFindPath_DiagonalPastAWall_DoesNotCutTheCorner(t *testing.T) {
	// Arrange: going ↗ from (1,2) to (2,1) would clip the wall at (2,2)
	g := mustGrid(t,
		"####",
		"#..#",
		"#.##",
		"####")

	// Act
	path, ok := g.FindPath(Tile{1, 2}, Tile{2, 1}, 100)

	// Assert: up first, then right
	want := []Tile{{1, 1}, {2, 1}}
	if !ok || !reflect.DeepEqual(path, want) {
		t.Errorf("path = %v, ok = %v, want %v", path, ok, want)
	}
}

func TestFindPath_OpenDiagonal_TakesIt(t *testing.T) {
	// Arrange
	g := mustGrid(t,
		"#####",
		"#...#",
		"#...#",
		"#...#",
		"#####")

	// Act
	path, ok := g.FindPath(Tile{1, 1}, Tile{3, 3}, 100)

	// Assert: two diagonal steps beat four straight ones
	want := []Tile{{2, 2}, {3, 3}}
	if !ok || !reflect.DeepEqual(path, want) {
		t.Errorf("path = %v, ok = %v, want %v", path, ok, want)
	}
}

func TestFindPath_GoalWalledOff_ReturnsNotOK(t *testing.T) {
	// Arrange: (5,1) is enclosed
	g := mustGrid(t,
		"#######",
		"#...#.#",
		"#######")

	// Act
	_, ok := g.FindPath(Tile{1, 1}, Tile{5, 1}, 100)

	// Assert
	if ok {
		t.Error("found a path to an enclosed tile")
	}
}

func TestFindPath_GoalIsWall_ReturnsNotOK(t *testing.T) {
	// Arrange
	g := mustGrid(t, "#####", "#.#.#", "#####")

	// Act
	_, ok := g.FindPath(Tile{1, 1}, Tile{2, 1}, 100)

	// Assert
	if ok {
		t.Error("found a path into a wall")
	}
}

func TestFindPath_SearchLimitExceeded_ReturnsNotOK(t *testing.T) {
	// Arrange: the goal is 10 tiles away, but we only allow 3 expansions
	g := mustGrid(t,
		"#############",
		"#...........#",
		"#############")

	// Act
	_, ok := g.FindPath(Tile{1, 1}, Tile{11, 1}, 3)

	// Assert
	if ok {
		t.Error("search should have given up")
	}
}

func TestFindPath_SameInput_SamePath(t *testing.T) {
	// Arrange: a wide room has many equally short paths
	g := DefaultZone()

	// Act
	a, _ := g.FindPath(Tile{2, 2}, Tile{40, 30}, 4096)
	b, _ := g.FindPath(Tile{2, 2}, Tile{40, 30}, 4096)

	// Assert
	if !reflect.DeepEqual(a, b) {
		t.Error("two identical searches returned different paths")
	}
}

// --- Monster navigation ---

// newWallWorld: Papa below a long wall, a wolf above it. The straight line
// between them is blocked; the way around is through the side columns.
func newWallWorld(t *testing.T) (*World, *Monster) {
	t.Helper()
	w := newTestWorld(t,
		"###########",
		"#.........#",
		"#.#######.#",
		"#.........#",
		"###########")
	w.Join("p1", "Papa")
	w.players["p1"].Pos = Vec2{5.5, 3.5}
	id := w.SpawnMonster("wolf", "Wolf", Vec2{5.5, 1.5}, 50)
	m := w.monsters[id]
	w.addThreat(m, "p1", 1) // the wolf is angry at Papa
	return w, m
}

func TestChase_TargetBehindWall_WalksAroundIt(t *testing.T) {
	// Arrange
	w, m := newWallWorld(t)

	// Act: about 10 tiles around at 4 tiles/s, give it 4 seconds
	for range 80 {
		w.Tick(0.05)
	}

	// Assert
	if d := m.Pos.Dist(w.players["p1"].Pos); d > m.stats.BiteRange {
		t.Errorf("wolf is %.2f tiles from Papa at %v, want within bite range", d, m.Pos)
	}
}

func TestChase_LineOfSight_DoesNotSearch(t *testing.T) {
	// Arrange: open corridor, Papa in plain sight
	w, wolf := newAIWorld(t, Vec2{6.5, 1.5})
	w.addThreat(w.monsters[wolf], "p1", 1) // out of melee range: anger it directly

	// Act
	w.Tick(0.05)

	// Assert: walking straight, no path cached
	if m := w.monsters[wolf]; m.path != nil {
		t.Errorf("path = %v, want nil when the target is visible", m.path)
	}
}

func TestChase_TargetUnreachable_MonsterEvades(t *testing.T) {
	// Arrange: two rooms with no door between them
	w := newTestWorld(t,
		"#########",
		"#...#...#",
		"#########")
	w.Join("p1", "Papa") // spawn (1.5, 1.5), left room
	id := w.SpawnMonster("wolf", "Wolf", Vec2{6.5, 1.5}, 50)
	m := w.monsters[id]
	w.addThreat(m, "p1", 1)

	// Act
	w.Tick(0.05)

	// Assert
	if m.ai != aiReturning {
		t.Errorf("ai = %d, want returning (target unreachable)", m.ai)
	}
}

func TestClearLine(t *testing.T) {
	// Arrange
	w := newTestWorld(t,
		"#######",
		"#.....#",
		"#..#..#",
		"#.....#",
		"#######")

	// Act / Assert
	if !w.clearLine(Vec2{1.5, 1.5}, Vec2{5.5, 1.5}) {
		t.Error("top corridor should be clear")
	}
	if w.clearLine(Vec2{1.5, 2.5}, Vec2{5.5, 2.5}) {
		t.Error("line through the pillar should be blocked")
	}
	if w.clearLine(Vec2{2.5, 1.5}, Vec2{4.5, 3.5}) {
		t.Error("diagonal grazing the pillar should be blocked for a 0.8 hitbox")
	}
}
