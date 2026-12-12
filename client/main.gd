extends Node2D
## Walking-skeleton client: connects, sends movement intent, draws the
## server's state. The server is the authority; we only render and smooth.
@onready var hud = $HUD

const TILE := 32.0          # pixels per tile
const SMOOTHING := 15.0     # higher = snappier interpolation toward server position
const MONSTER_COLOR := Color("#8b1a1a")
const FLOAT_DURATION := 1.0        # seconds a damage number stays visible
@export var server_url := "ws://localhost:8080/ws"
@export var player_name := ""   # empty = server picks "Hero N"
@export_enum("warrior", "mage") var player_class: String = "warrior"

var ws := WebSocketPeer.new()
var connecting := false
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
	"not_enough_mana": "Not enough mana",
	"unknown_ability": "Unknown ability",
	"full_health": "Already at full health",
}

const BASIC_ATTACK := {
	"id": "attack",
	"name": "Attack",
	"kind": "damage",
	"manaCost": 0,
	"cooldown": 1.5,
	"range": 1.5,
	"power": 10,
}

const ABILITY_COLORS := {
	"fireball": Color("#ff6b2b"),
	"frost_nova": Color("#60a5fa"),
	"arcane_mend": Color("#4ade80"),
	"heroic_strike": Color("#facc15"),
	"whirlwind": Color("#e5e7eb"),
	"battle_mend": Color("#4ade80"),
}

var abilities: Array = []          # action bar slots: [BASIC_ATTACK, ...class abilities]
var floaters: Array = []           # [{text, pos, age, color}]
var effects: Array = []            # [{kind, from, to, radius, age, duration, color}]

func _ready() -> void:
	hud.join_requested.connect(_on_join_requested)
	hud.ability_triggered.connect(_trigger_slot)
	var auto_join := false
	for arg in OS.get_cmdline_user_args():
		if arg.begins_with("--class="):
			player_class = arg.trim_prefix("--class=")
			auto_join = true
		elif arg.begins_with("--name="):
			player_name = arg.trim_prefix("--name=")
	if auto_join:
		_on_join_requested(player_name, player_class)
	else:
		hud.show_join(player_name, player_class)


func _on_join_requested(chosen_name: String, chosen_class: String) -> void:
	player_name = chosen_name
	player_class = chosen_class
	hud.hide_join()
	var err := ws.connect_to_url(server_url)
	if err != OK:
		push_error("Could not connect to %s (error %d)" % [server_url, err])
		hud.show_notice("Could not connect to %s" % server_url, Color.RED)
		hud.show_join(player_name, player_class)
		return
	connecting = true


func _process(delta: float) -> void:
	if not connecting:
		return
	ws.poll()
	match ws.get_ready_state():
		WebSocketPeer.STATE_OPEN:
			if not joined:
				_send("join", {"name": player_name, "class": player_class})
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
	for fx in effects:
		fx.age += delta
	effects = effects.filter(func(fx): return fx.age < fx.duration)
	if players.has(my_id):
		var me = players[my_id]
		hud.set_player_info(me.name, me.player_class, me.level)
		hud.update_action_bar(me.mana, me.cooldowns)
		hud.set_xp(me.xp, me.xp_next)
		hud.set_mana(me.mana, me.max_mana)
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
			abilities = [BASIC_ATTACK]
			for ab in msg.get("abilities", []):
				abilities.append(ab)
			hud.set_abilities(abilities)
			print("Joined as ", my_id)
		"player_joined":
			hud.show_notice("%s has joined" % msg.name)
		"player_left":
			hud.show_notice("%s has left" % msg.name)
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
				hud.show_notice("You died!", Color.RED)
		"heal":
			var healed = players.get(msg.target)
			if healed != null and int(msg.amount) > 0:
				floaters.append({
					"text": "+%d" % int(msg.amount),
					"pos": healed.pos,
					"age": 0.0,
					"color": Color("#4ade80"),
				})
		"ability_cast":
			var target_pos := Vector2(float(msg.x), float(msg.y))
			var caster_pos := target_pos
			if players.has(msg.source):
				caster_pos = players[msg.source].pos
			var color: Color = ABILITY_COLORS.get(msg.ability, Color.CYAN)
			effects.append({
				"kind": str(msg.kind),
				"from": caster_pos,
				"to": target_pos,
				"radius": float(msg.get("range", 1.2)),
				"age": 0.0,
				"duration": 0.30 if msg.kind == "damage" else 0.38,
				"color": color,
			})
		"action_failed":
			hud.show_notice(REASONS.get(msg.reason, "Can't do that"), Color.RED)
		"level_up":
			var who: String = players[msg.id].name if players.has(msg.id) else "Someone"
			hud.show_notice("%s reached level %d!" % [who, int(msg.level)], Color.GOLD)


func _draw() -> void:
	# Ground and walls
	draw_rect(Rect2(Vector2.ZERO, Vector2(map_size) * TILE), Color("#2d4a2b"))
	for w in walls:
		draw_rect(Rect2(Vector2(w[0], w[1]) * TILE, Vector2(TILE, TILE)), Color("#5a5a5a"))

	# Monsters first, so players are drawn on top
	for id in monsters:
		_draw_entity(monsters[id], false)
		_draw_aggro_marker(monsters[id])
		if id == target_id:
			_draw_outline(monsters[id], Color.YELLOW)
	for id in players:
		_draw_entity(players[id], id == my_id)
	for fx in effects:
		_draw_effect(fx)
	for f in floaters:
		var t: float = f.age / FLOAT_DURATION
		var pos: Vector2 = f.pos * TILE + Vector2(-6, -24 - t * 30)
		var c: Color = f.color
		c.a = 1.0 - t
		draw_string(ThemeDB.fallback_font, pos, f.text, HORIZONTAL_ALIGNMENT_LEFT, -1, 16, c)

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
		e.player_class = str(s.get("class", ""))
		e.mana = int(s.get("mana", 0))
		e.max_mana = int(s.get("maxMana", 0))
		e.level = int(s.get("level", 0))
		e.xp = int(s.get("xp", 0))
		e.xp_next = int(s.get("xpNext", 0))
		e.cooldowns = s.get("cooldowns", {})
		e.aggro = str(s.get("target", ""))  # monsters only: the player it is chasing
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
	if not joined:
		return
	# Left click: select the monster under the mouse (or nothing)
	if event is InputEventMouseButton and event.pressed and event.button_index == MOUSE_BUTTON_LEFT:
		target_id = _monster_at(get_global_mouse_position() / TILE)
	# QWERTY number row (1..9): trigger the matching action bar slot
	elif event is InputEventKey and event.pressed and not event.echo:
		if event.keycode >= KEY_1 and event.keycode <= KEY_9:
			_trigger_slot(event.keycode - KEY_1)


func _trigger_slot(slot: int) -> void:
	if not joined or slot < 0 or slot >= abilities.size():
		return
	var ab: Dictionary = abilities[slot]
	if ab.id == "attack":
		if target_id == "":
			hud.show_notice("Select a target first", Color.ORANGE)
			return
		_send("attack", {"target": target_id})
		return
	if ab.kind == "damage" and target_id == "":
		hud.show_notice("Select a target first", Color.ORANGE)
		return
	_send("cast", {"ability": ab.id, "target": target_id})


func _draw_effect(fx: Dictionary) -> void:
	var t: float = clampf(fx.age / fx.duration, 0.0, 1.0)
	var c: Color = fx.color
	if fx.kind == "damage":
		c.a = 1.0 - t
		var a: Vector2 = fx.from * TILE
		var b: Vector2 = fx.to * TILE
		draw_line(a, b, c, 4.0)
		draw_circle(b, (0.35 + t * 0.4) * TILE, Color(c.r, c.g, c.b, (1.0 - t) * 0.6))
	else:
		var max_r: float = maxf(fx.radius, 1.1) * TILE
		var r: float = max_r * (0.25 + 0.75 * t)
		var center: Vector2 = fx.from * TILE
		draw_circle(center, r, Color(c.r, c.g, c.b, (1.0 - t) * 0.22))
		draw_arc(center, r, 0.0, TAU, 32, Color(c.r, c.g, c.b, 1.0 - t), 3.0)
			
func _monster_at(world_pos: Vector2) -> String:
	for id in monsters:
		if monsters[id].pos.distance_to(world_pos) <= 0.6:
			return id
	return ""
	
func _draw_outline(e: Dictionary, color: Color) -> void:
	var size := Vector2(0.8, 0.8) * TILE
	draw_rect(Rect2(e.pos * TILE - size / 2, size), color, false, 2.0)


## Draws a "!" above a monster that is chasing someone: red when it is
## chasing you, orange when it is chasing another player.
func _draw_aggro_marker(m: Dictionary) -> void:
	if m.aggro == "":
		return
	var color := Color.RED if m.aggro == my_id else Color.ORANGE
	var pos: Vector2 = m.pos * TILE + Vector2(-4, -0.4 * TILE - 22)
	draw_string(ThemeDB.fallback_font, pos, "!", HORIZONTAL_ALIGNMENT_LEFT, -1, 20, color)
