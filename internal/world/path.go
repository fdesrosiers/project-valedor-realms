package world

// Pathfinding: A* ("A star") on the tile grid.
//
// The idea in one sentence: explore tiles in order of
//
//	f = g + h
//
// where g is the exact cost of the cheapest way we know from the start to a
// tile, and h is an estimate of the cost from that tile to the goal. Always
// expanding the tile with the smallest f means we look at promising tiles
// first and never waste time on ones leading away from the goal.
//
// A* returns the shortest path as long as h never OVERestimates the real cost
// (it is then called "admissible"). Our h is the octile distance, the exact
// cost on an empty grid, so it can only be equal or lower than reality.
//
// This file is pure: it only reads the Grid. The monster AI (monster_ai.go)
// decides when to call it and how to follow the result.

import (
	"container/heap"
	"math"
)

// Movement costs. A diagonal step is longer than a straight one: √2 ≈ 1.414.
const (
	costStraight = 1.0
	costDiagonal = math.Sqrt2
)

// neighbourDirs lists the 8 directions in a FIXED order. Go map iteration is
// random, slices are not: a fixed order keeps the search deterministic, so the
// same inputs always give the same path (a rule of this project).
var neighbourDirs = [8]Tile{
	{0, -1}, {1, 0}, {0, 1}, {-1, 0}, // straight: N, E, S, W
	{1, -1}, {1, 1}, {-1, 1}, {-1, -1}, // diagonal: NE, SE, SW, NW
}

// FindPath returns the tiles to walk through to go from `from` to `to`,
// excluding `from` and including `to`.
//
//   - ok == false means there is no path, or finding one needed more than
//     maxNodes expanded tiles. The cap bounds the CPU cost of one search: a
//     monster asking for an unreachable player must not scan the whole map
//     every few ticks.
//   - ok == true with an empty path means we are already on the goal tile.
func (g *Grid) FindPath(from, to Tile, maxNodes int) (path []Tile, ok bool) {
	if g.IsBlocked(to.X, to.Y) {
		return nil, false
	}
	if from == to {
		return []Tile{}, true
	}

	// Per-tile bookkeeping in flat slices indexed by y*Width+x.
	// Slices are much faster than maps for a dense grid, and have no random
	// iteration order.
	n := g.Width * g.Height
	gScore := make([]float64, n) // best known cost from start; +Inf = never reached
	cameFrom := make([]int, n)   // previous tile on the best known path; -1 = none
	closed := make([]bool, n)    // true once the tile's best path is final
	for i := range gScore {
		gScore[i] = math.Inf(1)
		cameFrom[i] = -1
	}

	start, goal := g.index(from), g.index(to)
	gScore[start] = 0
	open := &openList{}
	heap.Push(open, openNode{idx: start, f: octile(from, to), h: octile(from, to)})

	expanded := 0
	for open.Len() > 0 {
		cur := heap.Pop(open).(openNode)

		// "Lazy deletion": when we find a cheaper way to a tile we just push it
		// again instead of updating it inside the heap (container/heap can, but
		// it needs extra index tracking). Older, worse copies are then popped
		// later and skipped here.
		if closed[cur.idx] {
			continue
		}
		if cur.idx == goal {
			return g.reconstruct(cameFrom, start, goal), true
		}
		closed[cur.idx] = true
		expanded++
		if expanded > maxNodes {
			return nil, false // too expensive: treat as unreachable
		}

		curTile := g.tile(cur.idx)
		for _, d := range neighbourDirs {
			next := Tile{curTile.X + d.X, curTile.Y + d.Y}
			if !g.canStep(curTile, d) {
				continue
			}
			ni := g.index(next)
			if closed[ni] {
				continue
			}

			stepCost := costStraight
			if d.X != 0 && d.Y != 0 {
				stepCost = costDiagonal
			}
			tentative := gScore[cur.idx] + stepCost

			// "Relaxation": keep this way to `next` only if it beats the best
			// one we knew.
			if tentative < gScore[ni] {
				gScore[ni] = tentative
				cameFrom[ni] = cur.idx
				h := octile(next, to)
				heap.Push(open, openNode{idx: ni, f: tentative + h, h: h})
			}
		}
	}
	return nil, false // open list empty: the goal is walled off
}

// canStep reports whether an entity can move one tile from `from` in
// direction d.
//
// Diagonals are only allowed when BOTH straight neighbours are free. Hitboxes
// are 0.8 tiles wide, so "cutting the corner" would scrape the wall and get
// stuck in sweep():
//
//	S #     going from S to G diagonally is forbidden:
//	. G     the hitbox would clip the wall at top-right
func (g *Grid) canStep(from, d Tile) bool {
	if g.IsBlocked(from.X+d.X, from.Y+d.Y) {
		return false
	}
	if d.X != 0 && d.Y != 0 {
		if g.IsBlocked(from.X+d.X, from.Y) || g.IsBlocked(from.X, from.Y+d.Y) {
			return false
		}
	}
	return true
}

// reconstruct walks cameFrom backwards from the goal to the start, then
// reverses the result so it reads start -> goal.
func (g *Grid) reconstruct(cameFrom []int, start, goal int) []Tile {
	var path []Tile
	for i := goal; i != start; i = cameFrom[i] {
		path = append(path, g.tile(i))
	}
	for l, r := 0, len(path)-1; l < r; l, r = l+1, r-1 {
		path[l], path[r] = path[r], path[l]
	}
	return path
}

// octile is the exact cost between two tiles on an EMPTY 8-direction grid:
// take as many diagonal steps as possible (min(dx, dy) of them, √2 each), then
// go straight for the rest. Walls can only make the real path longer, so this
// never overestimates: A* stays optimal.
func octile(a, b Tile) float64 {
	dx := math.Abs(float64(a.X - b.X))
	dy := math.Abs(float64(a.Y - b.Y))
	return (dx + dy) + (costDiagonal-2*costStraight)*math.Min(dx, dy)
}

func (g *Grid) index(t Tile) int { return t.Y*g.Width + t.X }
func (g *Grid) tile(i int) Tile  { return Tile{i % g.Width, i / g.Width} }

// tileOf returns the tile containing a world position.
func tileOf(p Vec2) Tile {
	return Tile{int(math.Floor(p.X)), int(math.Floor(p.Y))}
}

// tileCenter returns the world position at the middle of a tile.
func tileCenter(t Tile) Vec2 {
	return Vec2{float64(t.X) + 0.5, float64(t.Y) + 0.5}
}

// --- Priority queue -------------------------------------------------------
//
// container/heap turns any type implementing heap.Interface into a binary
// heap: Push and Pop are O(log n), and Pop always returns the smallest element
// according to Less. That is exactly the "give me the most promising tile"
// operation A* needs.

type openNode struct {
	idx  int
	f, h float64
}

type openList []openNode

func (o openList) Len() int { return len(o) }

// Less orders by f, then by h, then by tile index.
//   - Lower h on equal f prefers tiles closer to the goal, which makes A*
//     dive toward it instead of exploring many equally good tiles.
//   - The index makes every comparison decisive: same input, same path.
func (o openList) Less(i, j int) bool {
	if o[i].f != o[j].f {
		return o[i].f < o[j].f
	}
	if o[i].h != o[j].h {
		return o[i].h < o[j].h
	}
	return o[i].idx < o[j].idx
}

func (o openList) Swap(i, j int) { o[i], o[j] = o[j], o[i] }
func (o *openList) Push(x any)   { *o = append(*o, x.(openNode)) }
func (o *openList) Pop() any {
	old := *o
	last := old[len(old)-1]
	*o = old[:len(old)-1]
	return last
}
