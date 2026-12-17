package world

// Monster navigation: how a chasing monster uses FindPath (path.go).
//
// Running A* for every monster on every tick would be wasteful, so a monster
// picks the cheapest option that works, in this order:
//
//  1. Line of sight: if the straight line to the player is clear, walk
//     straight at them, as before pathfinding existed. This is the common
//     case, costs no search, and gives the smoothest movement.
//  2. Cached path: otherwise follow the waypoints computed earlier.
//  3. New path: search again only when needed (no path yet, or the player
//     changed tile) AND at most once every RepathInterval seconds.
//  4. No path at all: the player is unreachable, so the monster gives up and
//     evades home. Otherwise players could stand behind a wall and kill a
//     monster that keeps pushing into that wall.

import "math"

const (
	// RepathInterval is the minimum time between two searches by one monster.
	// Players move about 5 tiles/s, so 0.4s means the path is at most ~2 tiles
	// out of date, which the line-of-sight shortcut covers once close.
	RepathInterval = 0.4
	// PathSearchLimit caps how many tiles one search may expand
	// (DefaultZone is 64x64 = 4096 tiles). Beyond that, "unreachable".
	PathSearchLimit = 1500
	// waypointReached is how close a monster must get to a waypoint's centre
	// before heading for the next one.
	waypointReached = 0.1
	// losStep is the spacing of the points sampled along a line-of-sight
	// check. It must stay well below 1 tile so no wall can hide between two
	// samples.
	losStep = 0.25
)

// navigateToward moves a monster one tick toward goal, around walls.
// It returns false if the goal is unreachable.
func (w *World) navigateToward(m *Monster, goal Vec2, dt float64) bool {
	step := m.stats.Speed * m.speedFactor() * dt // slowed monsters walk slower

	// 1. Line of sight: go straight and forget any old path.
	if w.clearLine(m.Pos, goal) {
		m.path = nil
		w.stepToward(m, goal, step)
		return true
	}

	// 3. (Re)compute the path if needed and allowed.
	goalTile := tileOf(goal)
	stale := len(m.path) == 0 || goalTile != m.pathGoal
	if stale && w.now >= m.repathAt {
		m.repathAt = w.now + RepathInterval
		tiles, ok := w.grid.FindPath(tileOf(m.Pos), goalTile, PathSearchLimit)
		if !ok {
			return false // 4. unreachable
		}
		// Convert tiles to world positions once, here, so following the path
		// is simple vector math.
		m.path = make([]Vec2, len(tiles))
		for i, t := range tiles {
			m.path[i] = tileCenter(t)
		}
		m.pathGoal = goalTile
	}

	// 2. Follow the path: drop waypoints we have reached, walk to the next.
	for len(m.path) > 0 && m.Pos.Dist(m.path[0]) <= waypointReached {
		m.path = m.path[1:]
	}
	if len(m.path) == 0 {
		// Path used up (or a search is throttled): head straight for the goal.
		// Wall sliding in moveX/moveY keeps this safe until the next search.
		w.stepToward(m, goal, step)
		return true
	}
	w.stepToward(m, m.path[0], step)
	return true
}

// stepToward moves a monster up to `step` tiles toward `to`, with wall
// collision. It never overshoots: overshooting a waypoint at a corner would
// push the hitbox into the wall.
func (w *World) stepToward(m *Monster, to Vec2, step float64) {
	d := to.Sub(m.Pos)
	dist := d.Len()
	if dist < epsilon {
		return
	}
	delta := d.Scale(math.Min(step, dist) / dist)
	m.Pos = w.moveX(m.Pos, delta.X)
	m.Pos = w.moveY(m.Pos, delta.Y)
}

// clearLine reports whether a hitbox could slide in a straight line from a to
// b without touching a wall. It samples points every losStep tiles along the
// segment and checks the whole 0.8x0.8 hitbox at each one with canOccupy.
// Checking the hitbox, not just the centre line, matters: a thin line can pass
// a pillar's corner that the body would hit.
func (w *World) clearLine(a, b Vec2) bool {
	d := b.Sub(a)
	samples := int(math.Ceil(d.Len() / losStep))
	for i := 1; i <= samples; i++ {
		p := a.Add(d.Scale(float64(i) / float64(samples)))
		if !w.canOccupy(p) {
			return false
		}
	}
	return true
}
