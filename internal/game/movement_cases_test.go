package game

import (
	"encoding/json"
	"flag"
	"math"
	"math/rand/v2"
	"os"
	"strings"
	"testing"

	"realm/internal/world"
)

// The client predicts movement with its own copy of the rule (movement.gd).
// Two copies in two languages will drift apart one day, unless something
// checks. This test writes what the server does to a file (a "golden file");
// client/tests/run_tests.gd replays the same inputs and must agree.
//
// If this test fails, the movement rule changed. If that was on purpose:
// update movement.gd, then regenerate the file with
//
//	go test ./internal/game -run Movement -update

var update = flag.Bool("update", false, "rewrite client/tests/movement_cases.json")

const casesFile = "../../client/tests/movement_cases.json"

type movementCase struct {
	Name      string       `json:"name"`
	Grid      []string     `json:"grid"`
	Start     [2]float64   `json:"start"`
	Speed     float64      `json:"speed"`
	DT        float64      `json:"dt"`
	Inputs    [][2]float64 `json:"inputs"`
	Positions [][2]float64 `json:"positions"` // after each input
}

func TestMovementCases_MatchTheClientFile(t *testing.T) {
	// Arrange + Act
	cases := []movementCase{
		{Name: "straight, then into the wall", Grid: []string{"#####", "#...#", "#####"}, Start: [2]float64{1.5, 1.5}, DT: 0.05,
			Inputs: repeatInput(15, 1, 0)},
		{Name: "diagonal is not faster", Grid: []string{"######", "#....#", "#....#", "#....#", "######"}, Start: [2]float64{1.5, 1.5}, DT: 0.05,
			Inputs: repeatInput(8, 1, 1)},
		{Name: "slide along a wall", Grid: []string{"##########", "#........#", "##########"}, Start: [2]float64{1.5, 1.5}, DT: 0.05,
			Inputs: append(repeatInput(12, 1, -1), repeatInput(12, -1, 1)...)},
		{Name: "no tunneling with a huge step", Grid: []string{"#########", "#..#....#", "#########"}, Start: [2]float64{1.5, 1.5}, DT: 1,
			Inputs: append(repeatInput(1, 1, 0), repeatInput(1, -1, 0)...)},
		// Beyond x = 128, 32-bit numbers round a player who touches a wall INTO it.
		// This case fails if movement.gd ever stores positions in a Vector2.
		{Name: "slide along a wall far from the origin", Grid: wideRoom(140, 8), Start: [2]float64{137.5, 1.5}, DT: 0.05,
			Inputs: repeatInput(15, 1, 1)},
		{Name: "random walk on the real map", Grid: gridRows(world.DefaultZone()),
			Start: [2]float64{world.DefaultSpawn.X, world.DefaultSpawn.Y}, DT: 0.05, Inputs: randomWalk(3000)},
	}
	for i := range cases {
		play(t, &cases[i])
	}

	// Assert
	if *update {
		if err := os.WriteFile(casesFile, append(mustJSON(cases), '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(casesFile)
	if err != nil {
		t.Fatal(err)
	}
	var want []movementCase
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	if len(want) != len(cases) {
		t.Fatalf("the file has %d cases, want %d: run with -update", len(want), len(cases))
	}
	for i, c := range cases {
		if len(want[i].Positions) != len(c.Positions) {
			t.Fatalf("%s: different length: run with -update", c.Name)
		}
		for j, p := range c.Positions {
			w := want[i].Positions[j]
			if math.Abs(p[0]-w[0]) > 1e-9 || math.Abs(p[1]-w[1]) > 1e-9 {
				t.Fatalf("%s, step %d: %v, the file has %v", c.Name, j, p, w)
			}
		}
	}
}

// play runs a case through the real World and fills Speed and Positions.
func play(t *testing.T, c *movementCase) {
	t.Helper()
	grid, err := world.ParseGrid(c.Grid)
	if err != nil {
		t.Fatal(err)
	}
	w := world.New(grid, world.Vec2{X: c.Start[0], Y: c.Start[1]})
	if _, err := w.Join("p1", "Papa"); err != nil {
		t.Fatal(err)
	}
	for i, in := range c.Inputs {
		w.QueueInput("p1", uint64(i+1), world.Vec2{X: in[0], Y: in[1]})
		w.Tick(c.DT)
		p, _ := w.Player("p1")
		c.Speed = p.Speed
		c.Positions = append(c.Positions, [2]float64{p.Pos.X, p.Pos.Y})
	}
}

func repeatInput(n int, dx, dy float64) [][2]float64 {
	out := make([][2]float64, n)
	for i := range out {
		out[i] = [2]float64{dx, dy}
	}
	return out
}

// randomWalk holds each direction for a while, bumping into plenty of pillars.
// The seed is fixed: same walk every time.
func randomWalk(steps int) [][2]float64 {
	rng := rand.New(rand.NewPCG(1, 2))
	var out [][2]float64
	for len(out) < steps {
		dx, dy := float64(rng.IntN(3)-1), float64(rng.IntN(3)-1)
		out = append(out, repeatInput(1+rng.IntN(25), dx, dy)...)
	}
	return out[:steps]
}

// wideRoom is an empty room with walls all around.
func wideRoom(width, height int) []string {
	rows := make([]string, height)
	for y := range rows {
		rows[y] = "#" + strings.Repeat(".", width-2) + "#"
	}
	rows[0] = strings.Repeat("#", width)
	rows[height-1] = rows[0]
	return rows
}

func gridRows(g *world.Grid) []string {
	rows := make([]string, g.Height)
	for y := range rows {
		var row strings.Builder
		for x := range g.Width {
			if g.IsBlocked(x, y) {
				row.WriteByte('#')
			} else {
				row.WriteByte('.')
			}
		}
		rows[y] = row.String()
	}
	return rows
}
