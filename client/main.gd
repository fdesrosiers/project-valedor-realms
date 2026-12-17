extends Node2D
## Walking-skeleton client: connects, sends movement intent, draws the
## server's state. The server is the authority; we only render and smooth.
@onready var notices: VBoxContainer = $UI/Notices
@onready var xp_bar: ProgressBar = $UI/XPBar

const TILE := 32.0          # pixels per tile
const SMOOTHING := 15.0     # higher = snappier interpolation toward server position
const MONSTER_COLOR := Color("#8b1a1a")
const FLOAT_DURATION := 1.0        # seconds a damage number stays visible
@export var server_url := "ws://localhost:8080/ws"
@export var player_name := ""   # empty = server picks "Hero N"

var ws := WebSocketPeer.new()
var joined := false
var my_id := ""
var map_size := Vector2i.ZERO
var walls: Array = []
var players := {}           # id -> {name, color, pos, target}
var last_input := Vector2.ZERO
var monsters := {}
var target_id := ""         # the monster we have selected ("" = none)

@onready var camera: Camera2D = $Camera2D

const REASONS := {
	"out_of_range": "Out of range",
	"cooldown": "Not ready yet",
	"invalid_target": "Invalid target",
}

var floaters: Array = []           # [{text, pos, age, color}]

func _ready() -> void:
	xp_bar.show_percentage = false     # first: removes the text's minimum size
	xp_bar.anchor_left = 0.5           # anchors: middle of the screen horizontally...
	xp_bar.anchor_right = 0.5
	xp_bar.anchor_top = 1.0            # ...and at the very bottom vertically
	xp_bar.anchor_bottom = 1.0
	xp_bar.offset_left = -200          # offsets relative to the anchors:
	xp_bar.offset_right = 200          # 400 px wide, centered
	xp_bar.offset_top = -32            # 16 px high,
	xp_bar.offset_bottom = -16         # 16 px above the bottom edge
		
	var err := ws.connect_to_url(server_url)
	if err != OK:
		push_error("Could not connect to %s (error %d)" % [server_url, err])


func _process(delta: float) -> void:
	ws.poll()
	match ws.get_ready_state():
		WebSocketPeer.STATE_OPEN:
			if not joined:
				_send("join", {"name": player_name})
				joined = true
			while ws.get_available_packet_count() > 0:
				_handle(ws.get_packet().get_string_from_utf8())
			_send_input()
		WebSocketPeer.STATE_CLOSED:
			push_warning("Disconnected (%d) %s" % [ws.get_close_code(), ws.get_close_reason()])
			set_process(false)

	# Smooth between 20 Hz server snapshots so movement looks fluid at 60+ fps.
	var t := clampf(delta * SMOOTHING, 0.0, 1.0)
	for store in [players, monsters]:
		for id in store:
			store[id].pos = store[id].pos.lerp(store[id].target, t)

	if players.has(my_id):
		camera.position = players[my_id].pos * TILE
	if target_id != "" and not monsters.has(target_id):
		target_id = ""
		
	for f in floaters:
		f.age += delta
	floaters = floaters.filter(func(f): return f.age < FLOAT_DURATION)
	if players.has(my_id):
		var me = players[my_id]
		xp_bar.max_value = max(me.xp_next, 1)
		xp_bar.value = me.xp
	queue_redraw()


func _send_input() -> void:
	var dir := Vector2(
		float(Input.is_key_pressed(KEY_D) or Input.is_key_pressed(KEY_RIGHT)) - float(Input.is_key_pressed(KEY_A) or Input.is_key_pressed(KEY_LEFT)),
		float(Input.is_key_pressed(KEY_S) or Input.is_key_pressed(KEY_DOWN)) - float(Input.is_key_pressed(KEY_W) or Input.is_key_pressed(KEY_UP)))
	if dir != last_input:   # only send when intent changes
		last_input = dir
		_send("input", {"dx": dir.x, "dy": dir.y})


func _send(type: String, data: Dictionary = {}) -> void:
	ws.send_text(JSON.stringify({"type": type, "data": data}))

func _handle(text: String) -> void:
	var msg = JSON.parse_string(text)
	if typeof(msg) != TYPE_DICTIONARY:
		return
	match msg.get("type"):
		"welcome":
			my_id = msg.id
			map_size = Vector2i(int(msg.map.width), int(msg.map.height))
			walls = msg.map.walls
			print("Joined as ", my_id)
		"player_joined":
			_show_notice("%s has joined" % msg.name)
		"player_left":
			_show_notice("%s has left" % msg.name)
		"state":
			_sync(players, msg.players)
			_sync(monsters, msg.get("monsters", []), MONSTER_COLOR)
		"damage":
			var e = monsters.get(msg.target, players.get(msg.target))
			if e != null:
				floaters.append({
					"text": "-%d" % int(msg.amount),
					"pos": e.pos,
					"age": 0.0,
					"color": Color.YELLOW if msg.source == my_id else Color.WHITE,
				})
			if msg.killed and msg.target == my_id:
				_show_notice("You died!", Color.RED)
		"action_failed":
			_show_notice(REASONS.get(msg.reason, "Can't do that"), Color.RED)
		"level_up":
			var who: String = players[msg.id].name if players.has(msg.id) else "Someone"
			_show_notice("%s reached level %d!" % [who, int(msg.level)], Color.GOLD)


func _draw() -> void:
	# Ground and walls
	draw_rect(Rect2(Vector2.ZERO, Vector2(map_size) * TILE), Color("#2d4a2b"))
	for w in walls:
		draw_rect(Rect2(Vector2(w[0], w[1]) * TILE, Vector2(TILE, TILE)), Color("#5a5a5a"))

	# Monsters first, so players are drawn on top
	for id in monsters:
		_draw_entity(monsters[id], false)
		if id == target_id:
			_draw_outline(monsters[id], Color.YELLOW)
	for id in players:
		_draw_entity(players[id], id == my_id)
	for f in floaters:
		var t: float = f.age / FLOAT_DURATION
		var pos: Vector2 = f.pos * TILE + Vector2(-6, -24 - t * 30)
		var c: Color = f.color
		c.a = 1.0 - t
		draw_string(ThemeDB.fallback_font, pos, f.text, HORIZONTAL_ALIGNMENT_LEFT, -1, 16, c)

func _show_notice(text: String, color: Color = Color.WHITE) -> void:
	var label := Label.new()
	label.text = text
	label.add_theme_color_override("font_color", color)
	notices.add_child(label)

	await get_tree().create_timer(4.0).timeout

	label.queue_free()

## Updates a store (players or monsters) from a list received from the server.
func _sync(store: Dictionary, list: Array, default_color: Color = Color.WHITE) -> void:
	var seen := {}
	for s in list:
		seen[s.id] = true
		var target := Vector2(s.x, s.y)
		if not store.has(s.id):
			store[s.id] = {"name": s.name, "pos": target, "target": target}
		var e = store[s.id]
		e.target = target
		e.hp = int(s.hp)
		e.max_hp = int(s.maxHp)
		e.level = int(s.get("level", 0))
		e.xp = int(s.get("xp", 0))
		e.xp_next = int(s.get("xpNext", 0))
		e.color = Color(s.color) if s.has("color") else default_color
	for id in store.keys():
		if not seen.has(id):
			store.erase(id)

func _draw_entity(e: Dictionary, outline: bool) -> void:
	var size := Vector2(0.8, 0.8) * TILE
	var top_left: Vector2 = e.pos * TILE - size / 2
	draw_rect(Rect2(top_left, size), e.color)
	if outline:
		draw_rect(Rect2(top_left, size), Color.WHITE, false, 2.0)
	_draw_health_bar(top_left, size.x, e.hp, e.max_hp)
	var label: String = e.name
	if e.level > 0:
		label += " (%d)" % e.level
	draw_string(ThemeDB.fallback_font, top_left + Vector2(0, -10), label, HORIZONTAL_ALIGNMENT_LEFT, -1, 12)


func _draw_health_bar(top_left: Vector2, width: float, hp: int, max_hp: int) -> void:
	if max_hp <= 0:
		return
	var bar_pos := top_left + Vector2(0, -6)
	draw_rect(Rect2(bar_pos, Vector2(width, 4)), Color("#400000"))       # background: missing health
	var ratio := clampf(float(hp) / float(max_hp), 0.0, 1.0)
	draw_rect(Rect2(bar_pos, Vector2(width * ratio, 4)), Color("#3cb44b")) # green: remaining health
	
func _unhandled_input(event: InputEvent) -> void:
	# Left click: select the monster under the mouse (or nothing)
	if event is InputEventMouseButton and event.pressed and event.button_index == MOUSE_BUTTON_LEFT:
		target_id = _monster_at(get_global_mouse_position() / TILE)
	# Key 1: attack the current target
	elif event is InputEventKey and event.pressed and not event.echo and event.keycode == KEY_1:
		if target_id != "":
			_send("attack", {"target": target_id})
			
func _monster_at(world_pos: Vector2) -> String:
	for id in monsters:
		if monsters[id].pos.distance_to(world_pos) <= 0.6:
			return id
	return ""
	
func _draw_outline(e: Dictionary, color: Color) -> void:
	var size := Vector2(0.8, 0.8) * TILE
	draw_rect(Rect2(e.pos * TILE - size / 2, size), color, false, 2.0)
