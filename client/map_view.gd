extends Node2D
## Draws the terrain sent by the server: ground first, then what stands on it.
##
## The map never changes, so it is drawn ONCE: Godot keeps the drawing commands
## of a node until queue_redraw(). (main.gd redraws every frame because things
## move there.) It is cut into chunks of 16 x 16 tiles, each its own node, so
## Godot can skip the ones outside the screen.
##
## No image files: everything is simple shapes. The variation (tree sizes, grass
## blades...) comes from _rand, which always gives the same number for the same
## tile, so the forest looks the same every time and on every screen.
##
## To add a tile: one line in content/tiles.json, then a case in _draw_ground or
## _draw_object. A name this script doesn't know is still drawn, as plain grass
## or as a grey block.

const CHUNK := 16
const GROUND_COLORS := {
	"grass": Color("#4a7a3c"),
	"flowers": Color("#4a7a3c"),
	"forest_floor": Color("#2f4a32"),
	"path": Color("#8a7350"),
	"bridge": Color("#2b5f86"),
	"water": Color("#2b5f86"),
	"ruin_floor": Color("#4b505c"),
	"cliff": Color("#3a3d47"),
}
const FLOWER_COLORS := [Color("#f4d35e"), Color("#ee6c8a"), Color("#e8e8f5"), Color("#a78bfa")]

var _rows: Array = []
var _names := {}      # character -> tile name
var _tile := 32.0


func setup(rows: Array, legend: Dictionary, tile: float) -> void:
	_rows = rows
	_tile = tile
	for character in legend:
		_names[character] = legend[character].name
	show_behind_parent = true   # main.gd draws players and monsters on top
	for child in get_children():
		child.queue_free()
	# Two passes over the whole map: a tree may stick out over the next chunk,
	# whose ground must not be drawn on top of it.
	for draw_tile in [_draw_ground, _draw_object]:
		for cy in range(0, _rows.size(), CHUNK):
			for cx in range(0, _rows[0].length(), CHUNK):
				var chunk := Node2D.new()
				chunk.draw.connect(_draw_chunk.bind(chunk, cx, cy, draw_tile))
				add_child(chunk)


func _draw_chunk(on: Node2D, cx: int, cy: int, draw_tile: Callable) -> void:
	for y in range(cy, mini(cy + CHUNK, _rows.size())):
		for x in range(cx, mini(cx + CHUNK, _rows[0].length())):
			draw_tile.call(on, x, y)


func _name_at(x: int, y: int) -> String:
	if y < 0 or y >= _rows.size() or x < 0 or x >= _rows[0].length():
		return "cliff"
	return _names.get(_rows[y][x], "")


## A number in [0, 1) that depends only on the tile and on n.
func _rand(x: int, y: int, n: int = 0) -> float:
	return fposmod(sin(x * 127.1 + y * 311.7 + n * 74.7) * 43758.5453, 1.0)


## What lies under a tree or a house: the same ground as next to it.
func _ground_at(x: int, y: int) -> String:
	var here := _name_at(x, y)
	if GROUND_COLORS.has(here):
		return here
	for d in [Vector2i(0, 1), Vector2i(1, 0), Vector2i(-1, 0), Vector2i(0, -1)]:
		var near := _name_at(x + d.x, y + d.y)
		if here == "campfire" and near == "path":
			return near
		if near in ["grass", "flowers", "forest_floor", "ruin_floor"]:
			return "grass" if near == "flowers" else near
	return "forest_floor" if here == "tree" else "grass"


# --- Ground --------------------------------------------------------------

func _draw_ground(on: Node2D, x: int, y: int) -> void:
	var kind := _ground_at(x, y)
	var at := Vector2(x, y) * _tile
	var color: Color = GROUND_COLORS[kind]
	color = color.lightened(_rand(x, y) * 0.05)
	# Half a pixel bigger, so no thin line shows between two tiles.
	on.draw_rect(Rect2(at, Vector2(_tile, _tile) + Vector2(0.5, 0.5)), color)
	match kind:
		"grass", "flowers":
			_draw_blades(on, x, y, at, color.lightened(0.16), 3)
			if kind == "flowers":
				for i in 3:
					var p := at + Vector2(4 + _rand(x, y, 20 + i) * 24, 4 + _rand(x, y, 30 + i) * 24)
					var c: Color = FLOWER_COLORS[int(_rand(x, y, 40 + i) * FLOWER_COLORS.size())]
					on.draw_circle(p, 2.4, c)
					on.draw_circle(p, 0.9, Color("#7c5a1e"))
		"forest_floor":
			_draw_grass_fringe(on, x, y, at)
			if _rand(x, y, 1) < 0.45:
				_draw_blades(on, x, y, at, color.lightened(0.12), 2)
			if _rand(x, y, 2) < 0.35:   # a dead leaf
				on.draw_circle(at + Vector2(_rand(x, y, 3), _rand(x, y, 4)) * 28.0 + Vector2(2, 2), 1.8, Color("#6b5232"))
		"path":
			for i in 2:
				on.draw_circle(at + Vector2(3 + _rand(x, y, 5 + i) * 26, 3 + _rand(x, y, 8 + i) * 26), 1.6, color.darkened(0.18))
			_draw_edges(on, x, y, at, ["path", "bridge"], color.darkened(0.22), 2.0)
		"water":
			if _rand(x, y, 6) < 0.4:
				var wave := at + Vector2(4 + _rand(x, y, 7) * 12, 6 + _rand(x, y, 8) * 20)
				on.draw_line(wave, wave + Vector2(10, 0), color.lightened(0.22), 1.5)
			_draw_edges(on, x, y, at, ["water", "bridge"], Color("#9cc7d8"), 3.0)
		"bridge":
			for i in 4:
				on.draw_rect(Rect2(at + Vector2(i * 8, 0), Vector2(7, _tile)), Color("#7a5a36").lightened(_rand(x, y, i) * 0.12))
			_draw_edges(on, x, y, at, ["bridge", "path"], Color("#4a341d"), 3.0)
		"ruin_floor":
			on.draw_rect(Rect2(at + Vector2(1, 1), Vector2(30, 30)), color.darkened(0.2), false, 1.0)
			if _rand(x, y, 9) < 0.25:   # a crack
				var a := at + Vector2(6, 6 + _rand(x, y, 10) * 16)
				on.draw_polyline([a, a + Vector2(8, 5), a + Vector2(13, 2), a + Vector2(20, 8)], color.darkened(0.35), 1.0)
		"cliff":
			var top := at + Vector2(16 + (_rand(x, y, 11) - 0.5) * 12, 4 + _rand(x, y, 12) * 8)
			on.draw_colored_polygon([at + Vector2(1, 31), top, at + Vector2(31, 31)], color.lightened(0.14))
			on.draw_colored_polygon([top, at + Vector2(31, 31), top + Vector2(-3, 27 - top.y + at.y)], color.darkened(0.15))


func _draw_blades(on: Node2D, x: int, y: int, at: Vector2, color: Color, count: int) -> void:
	for i in count:
		var p := at + Vector2(3 + _rand(x, y, 50 + i) * 26, 8 + _rand(x, y, 60 + i) * 22)
		on.draw_line(p, p + Vector2((_rand(x, y, 70 + i) - 0.5) * 4, -5), color, 1.2)


## Grass creeping over the edge of the forest floor, so the meadow doesn't end in
## a staircase of squares.
func _draw_grass_fringe(on: Node2D, x: int, y: int, at: Vector2) -> void:
	for d in [Vector2i(0, -1), Vector2i(1, 0), Vector2i(0, 1), Vector2i(-1, 0)]:
		if not _ground_at(x + d.x, y + d.y) in ["grass", "flowers"]:
			continue
		var edge := at + Vector2(16, 16) + Vector2(d) * 16.0
		var along := Vector2(d.y, d.x)
		for i in 5:
			var p := edge + along * (i * 7.0 - 14.0)
			on.draw_circle(p, 4.0 + _rand(x, y, 80 + i) * 7.0, GROUND_COLORS.grass.lightened(0.025))


## Draws a line on each side where the neighbour is something else.
func _draw_edges(on: Node2D, x: int, y: int, at: Vector2, same: Array, color: Color, width: float) -> void:
	var far := at + Vector2(_tile, _tile)
	if not _ground_at(x, y - 1) in same:
		on.draw_line(at, Vector2(far.x, at.y), color, width)
	if not _ground_at(x, y + 1) in same:
		on.draw_line(Vector2(at.x, far.y), far, color, width)
	if not _ground_at(x - 1, y) in same:
		on.draw_line(at, Vector2(at.x, far.y), color, width)
	if not _ground_at(x + 1, y) in same:
		on.draw_line(Vector2(far.x, at.y), far, color, width)


# --- Objects -------------------------------------------------------------

func _draw_object(on: Node2D, x: int, y: int) -> void:
	var kind := _name_at(x, y)
	var at := Vector2(x, y) * _tile
	var mid := at + Vector2(16, 16)
	match kind:
		"tree":
			_draw_tree(on, x, y, mid)
		"rock":
			on.draw_circle(mid + Vector2(2, 7), 12.0, Color(0, 0, 0, 0.25))
			on.draw_colored_polygon([mid + Vector2(-13, 8), mid + Vector2(-9, -6), mid + Vector2(1, -11), mid + Vector2(11, -4), mid + Vector2(13, 8)], Color("#7b808c"))
			on.draw_colored_polygon([mid + Vector2(-9, -6), mid + Vector2(1, -11), mid + Vector2(3, -2), mid + Vector2(-5, 1)], Color("#9aa0ad"))
		"house":
			# A house is a rectangle of tiles: draw it whole, from its corner.
			if _name_at(x - 1, y) != "house" and _name_at(x, y - 1) != "house":
				_draw_house(on, x, y, at)
		"fence":
			var wood := Color("#8b6b43")
			for d in [Vector2i(1, 0), Vector2i(0, 1)]:
				if _name_at(x + d.x, y + d.y) == "fence":
					for shift in [-5, 3]:
						on.draw_line(mid + Vector2(0, shift), mid + Vector2(d) * _tile + Vector2(0, shift), wood.darkened(0.15), 3.0)
			on.draw_rect(Rect2(mid + Vector2(-4, -13), Vector2(8, 24)), wood)
			on.draw_rect(Rect2(mid + Vector2(-4, -13), Vector2(8, 4)), wood.lightened(0.25))
		"campfire":
			for r in [90.0, 60.0, 34.0]:   # warm light on the ground
				on.draw_circle(mid, r, Color(1.0, 0.62, 0.2, 0.07))
			for i in 8:
				on.draw_circle(mid + Vector2.from_angle(i * TAU / 8) * 13.0, 4.0, Color("#6f737d"))
			on.draw_line(mid + Vector2(-8, 5), mid + Vector2(8, -3), Color("#5b3a1e"), 5.0)
			on.draw_line(mid + Vector2(-8, -3), mid + Vector2(8, 5), Color("#5b3a1e"), 5.0)
			on.draw_colored_polygon([mid + Vector2(-8, 3), mid + Vector2(0, -17), mid + Vector2(8, 3)], Color("#f97316"))
			on.draw_colored_polygon([mid + Vector2(-4, 3), mid + Vector2(0, -9), mid + Vector2(4, 3)], Color("#fde047"))
		"ruin_wall":
			var stone := Color("#767c8a").darkened(_rand(x, y) * 0.15)
			on.draw_rect(Rect2(at + Vector2(3, 5), Vector2(_tile, _tile)), Color(0, 0, 0, 0.22))
			on.draw_rect(Rect2(at, Vector2(_tile, _tile)), stone.darkened(0.3))
			on.draw_rect(Rect2(at + Vector2(0, 0), Vector2(_tile, 22)), stone)
			on.draw_line(at + Vector2(0, 11), at + Vector2(_tile, 11), stone.darkened(0.2), 1.0)
			on.draw_line(at + Vector2(8 + _rand(x, y, 1) * 16, 0), at + Vector2(8 + _rand(x, y, 1) * 16, 11), stone.darkened(0.2), 1.0)
			if _rand(x, y, 2) < 0.4:   # moss
				on.draw_circle(at + Vector2(6 + _rand(x, y, 3) * 20, 20), 4.0, Color("#4d7a45"))
		"moon_seal":
			for r in [110.0, 74.0, 44.0]:
				on.draw_circle(mid, r, Color(0.55, 0.7, 1.0, 0.08))
			on.draw_circle(mid, 15.0, Color("#39415a"))
			on.draw_arc(mid, 15.0, 0.0, TAU, 32, Color("#a5c4ff"), 2.0)
			on.draw_circle(mid, 9.0, Color("#dbe7ff"))           # a crescent: a bright disc...
			on.draw_circle(mid + Vector2(4, -2), 8.0, Color("#39415a"))   # ...minus a dark one
			on.draw_polyline([mid + Vector2(-14, 6), mid + Vector2(-4, 3), mid + Vector2(1, 9), mid + Vector2(10, 12)], Color("#11151f"), 2.0)
		_:
			if not GROUND_COLORS.has(kind) and kind != "floor":   # unknown: visible, not fatal
				on.draw_rect(Rect2(at, Vector2(_tile, _tile)), Color("#5a5a5a"))


func _draw_tree(on: Node2D, x: int, y: int, mid: Vector2) -> void:
	var size := 15.0 + _rand(x, y) * 5.0
	var center := mid + Vector2((_rand(x, y, 1) - 0.5) * 6, -5)
	var leaves := Color("#2c5b34").lerp(Color("#3f7a3a"), _rand(x, y, 2))
	if _rand(x, y, 3) < 0.06:
		leaves = Color("#8a5a2b")   # a few trees feel winter coming
	on.draw_circle(mid + Vector2(3, 11), size * 0.75, Color(0, 0, 0, 0.25))
	on.draw_rect(Rect2(mid + Vector2(-3, 2), Vector2(6, 13)), Color("#553b22"))
	on.draw_circle(center, size, leaves.darkened(0.25))
	on.draw_circle(center + Vector2(-2, -3), size * 0.8, leaves)
	on.draw_circle(center + Vector2(-5, -7), size * 0.42, leaves.lightened(0.14))


func _draw_house(on: Node2D, x: int, y: int, at: Vector2) -> void:
	var tiles := Vector2i(1, 1)
	while _name_at(x + tiles.x, y) == "house":
		tiles.x += 1
	while _name_at(x, y + tiles.y) == "house":
		tiles.y += 1
	var size := Vector2(tiles) * _tile
	var wall_height := 34.0
	var roof := Color("#8c4a35").lerp(Color("#5a6684"), _rand(x, y))
	var roof_size := Vector2(size.x, size.y - wall_height)
	on.draw_rect(Rect2(at + Vector2(6, 10), size), Color(0, 0, 0, 0.25))
	# Front wall, door and lit windows
	var wall := at + Vector2(4, roof_size.y)
	on.draw_rect(Rect2(wall, Vector2(size.x - 8, wall_height)), Color("#cbb48e"))
	on.draw_rect(Rect2(wall, Vector2(size.x - 8, 6)), Color(0, 0, 0, 0.25))
	var door := at + Vector2(size.x / 2 - 9, size.y - 26)
	on.draw_rect(Rect2(door, Vector2(18, 26)), Color("#5a3b20"))
	on.draw_circle(door + Vector2(14, 14), 1.5, GROUND_COLORS.path.lightened(0.4))
	for window_x in [size.x * 0.2, size.x * 0.8]:
		on.draw_rect(Rect2(at + Vector2(window_x - 7, size.y - 25), Vector2(14, 12)), Color("#5a3b20"))
		on.draw_rect(Rect2(at + Vector2(window_x - 5, size.y - 23), Vector2(10, 8)), Color("#ffd98a"))
	# Roof: two slopes, seen from above
	on.draw_rect(Rect2(at + Vector2(-3, -4), Vector2(size.x + 6, roof_size.y / 2 + 4)), roof.darkened(0.18))
	on.draw_rect(Rect2(at + Vector2(-3, roof_size.y / 2), Vector2(size.x + 6, roof_size.y / 2 + 2)), roof)
	for line_y in range(8, int(roof_size.y), 9):
		on.draw_line(at + Vector2(-3, line_y), at + Vector2(size.x + 3, line_y), roof.darkened(0.3), 1.0)
	on.draw_line(at + Vector2(-3, roof_size.y / 2), at + Vector2(size.x + 3, roof_size.y / 2), roof.lightened(0.25), 3.0)
	on.draw_rect(Rect2(at + Vector2(size.x * 0.75, -8), Vector2(12, 18)), Color("#6f737d"))
