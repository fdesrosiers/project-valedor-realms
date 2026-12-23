extends RefCounted
## The server's movement rule, copied: internal/world/movement.go (step) and
## world.go (moveX, moveY, sweep). Prediction only works if both give the SAME
## result, so change one, change both, then run the tests that compare them:
##
##   go test ./internal/game -run Movement -update
##   godot --headless --path client --script res://tests/run_tests.gd
##
## Why x and y are separate floats and not a Vector2: a GDScript float has 64
## bits like the server's, but a Vector2 stores 32-bit numbers. Those are too
## coarse for the 0.000001 gap (EPSILON) kept between a player and a wall. On
## today's 64-tile map the rounding happens to fall on the safe side, but beyond
## x = 128 it puts us just inside the wall, and we walk on through it.

const HALF := 0.4          # half of the player's 0.8 x 0.8 hitbox
const EPSILON := 0.000001

var _width: int
var _height: int
var _walls := {}           # Vector2i -> true


func _init(width: int, height: int, walls: Array) -> void:
	_width = width
	_height = height
	for w in walls:
		_walls[Vector2i(int(w[0]), int(w[1]))] = true


## Moves a hitbox centred at (x, y) by `distance` in a direction. Returns [x, y].
## X first, then Y: that is what makes players slide along walls.
func step(x: float, y: float, dir_x: float, dir_y: float, distance: float) -> PackedFloat64Array:
	var length := sqrt(dir_x * dir_x + dir_y * dir_y)
	var scale := distance / length if length > 1.0 else distance   # diagonals are not faster
	x = _sweep(x, dir_x * scale, y, true)
	y = _sweep(y, dir_y * scale, x, false)
	return PackedFloat64Array([x, y])


## Moves along one axis, stopping flush against the first blocked line of
## tiles. `other` is the position on the axis that does not change.
func _sweep(c: float, d: float, other: float, horizontal: bool) -> float:
	var low := floori(other - HALF)
	var high := floori(other + HALF)
	if d > 0.0:
		for line in range(floori(c + HALF) + 1, floori(c + d + HALF) + 1):
			if _line_blocked(line, low, high, horizontal):
				return float(line) - HALF - EPSILON
	elif d < 0.0:
		for line in range(floori(c - HALF) - 1, floori(c + d - HALF) - 1, -1):
			if _line_blocked(line, low, high, horizontal):
				return float(line + 1) + HALF + EPSILON
	return c + d


func _line_blocked(line: int, low: int, high: int, horizontal: bool) -> bool:
	for i in range(low, high + 1):
		var tile := Vector2i(line, i) if horizontal else Vector2i(i, line)
		if tile.x < 0 or tile.y < 0 or tile.x >= _width or tile.y >= _height or _walls.has(tile):
			return true
	return false
