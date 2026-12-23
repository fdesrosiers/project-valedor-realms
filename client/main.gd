extends Node2D
## Client: connects, sends intent (keys, clicks), draws the server's state.
## The server is the authority; we only render, smooth and forward input.
@onready var hud = $HUD
@onready var camera: Camera2D = $Camera2D

const TILE := 32.0          # pixels per tile
const SMOOTHING := 15.0     # higher = snappier interpolation toward server position
const MONSTER_COLOR := Color("#8b1a1a")
const GOLD := Color("#facc15")
const FLOAT_DURATION := 1.0 # seconds a floating text stays visible
const CLICK_RADIUS := 0.6   # tiles: how close a click must be to select something
const QUEST_RANGE := 3.0    # tiles: same as the server's QuestRange (UX only, the server checks)
const NPC_COLOR := Color("#c4b5fd")
@export var server_url := "ws://localhost:8080/ws"
@export var player_name := ""   # empty = server picks "Hero N"
@export_enum("warrior", "mage") var player_class: String = "warrior"

var ws := WebSocketPeer.new()
var connecting := false
var joined := false
var my_id := ""
var map_size := Vector2i.ZERO
var walls: Array = []
var players := {}           # id -> {name, pos, target, hp, effects, ...}
var monsters := {}
var loot := {}              # id -> {name, pos}
var last_input := Vector2.ZERO
var target_id := ""         # selected monster OR player ("" = none)
var party_leader := ""
var party_members: Array = []   # player ids, me included; empty = no party
var invite_from := ""       # who invited us ("" = no pending invite)
var npcs := {}              # id -> {id, name, pos}; static, from welcome
var quests: Array = []      # my quest log, as last sent by the server
var quests_received := false
var talking_to := ""        # NPC whose quest dialog is open ("" = none)

const REASONS := {
	"out_of_range": "Out of range",
	"cooldown": "Not ready yet",
	"invalid_target": "Invalid target",
	"not_enough_mana": "Not enough mana",
	"unknown_ability": "Unknown ability",
	"full_health": "Already at full health",
	"stunned": "You are stunned!",
	"already_in_party": "Already in a party",
	"party_full": "The party is full",
	"no_invite": "No pending invite",
	"not_in_party": "You are not in a party",
	"bag_full": "Your bag is full",
	"invalid_item": "Invalid item",
	"quest_unavailable": "Quest not available",
	"quest_not_ready": "Quest objectives are not complete",
}

const JOIN_REFUSALS := {
	"already_online": "This character is already playing",
	"load_failed": "This character's save could not be read (see the server log)",
	"unknown_class": "Unknown class",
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
	"shield_wall": Color("#67e8f9"),
	"taunt": Color("#ef4444"),
}

const EFFECT_LABELS := {"slow": "Slowed", "dot": "Burning", "shield": "Shield", "stun": "Stunned!", "taunt": "Taunted!"}
const EFFECT_COLORS := {
	"slow": Color("#60a5fa"),
	"dot": Color("#ff6b2b"),
	"shield": Color("#67e8f9"),
	"stun": Color("#fde047"),
	"taunt": Color("#ef4444"),
}

var abilities: Array = []          # action bar slots: [BASIC_ATTACK, ...class abilities]
var floaters: Array = []           # [{text, pos, age, color}]
var effects: Array = []            # visual effects: [{kind, from, to, radius, age, duration, color}]

func _ready() -> void:
	hud.join_requested.connect(_on_join_requested)
	hud.ability_triggered.connect(_trigger_slot)
	hud.invite_answered.connect(_answer_invite)
	hud.item_used.connect(func(index: int): _send("use_item", {"index": index}))
	hud.item_unequipped.connect(func(slot: String): _send("unequip", {"slot": slot}))
	hud.party_leave_requested.connect(func(): _send("party_leave"))
	hud.quest_accept_requested.connect(func(quest_id: String): _send("quest_accept", {"quest": quest_id}))
	hud.quest_complete_requested.connect(func(quest_id: String): _send("quest_complete", {"quest": quest_id}))
	hud.quest_abandon_requested.connect(func(quest_id: String): _send("quest_abandon", {"quest": quest_id}))
	hud.quest_dialog_closed.connect(func(): talking_to = "")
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
			if my_id == "":   # never got in: back to the picker, with the reason
				connecting = false
				joined = false
				hud.show_join(player_name, player_class,
					JOIN_REFUSALS.get(ws.get_close_reason(), "Could not join the server"))
				ws = WebSocketPeer.new()
				return
			hud.show_notice("Disconnected from the server", Color.RED)
			set_process(false)

	# Smooth between 20 Hz server snapshots so movement looks fluid at 60+ fps.
	var t := clampf(delta * SMOOTHING, 0.0, 1.0)
	for store in [players, monsters]:
		for id in store:
			store[id].pos = store[id].pos.lerp(store[id].target, t)

	# Same idea for danger zones: keep filling them between two snapshots.
	for id in monsters:
		var cast = monsters[id].cast
		if cast != null:
			cast.remaining = maxf(0.0, float(cast.remaining) - delta)

	if players.has(my_id):
		camera.position = players[my_id].pos * TILE
	if target_id != "" and not monsters.has(target_id) and not players.has(target_id):
		target_id = ""   # the target died or left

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
		hud.set_effects(me.effects)
		# Walking away from an NPC closes its dialog, like in WoW.
		if talking_to != "" and me.pos.distance_to(npcs[talking_to].pos) > QUEST_RANGE + 1.0:
			_close_quest_dialog()
	hud.set_party(_party_rows())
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
			for n in msg.get("npcs", []):
				npcs[n.id] = {"id": n.id, "name": n.name, "pos": Vector2(n.x, n.y)}
			print("Joined as ", my_id)
		"player_joined":
			hud.show_notice("%s has joined" % msg.name)
		"player_left":
			hud.show_notice("%s has left" % msg.name)
		"state":
			_sync(players, msg.players)
			_sync(monsters, msg.get("monsters", []), MONSTER_COLOR)
			_sync_loot(msg.get("loot", []))
		"damage":
			var e = monsters.get(msg.target, players.get(msg.target))
			if e != null:
				_float("-%d" % int(msg.amount), e.pos, Color.YELLOW if msg.source == my_id else Color.WHITE)
			if msg.killed and msg.target == my_id:
				hud.show_notice("You died!", Color.RED)
		"heal":
			var healed = players.get(msg.target)
			if healed != null and int(msg.amount) > 0:
				_float("+%d" % int(msg.amount), healed.pos, Color("#4ade80"))
		"ability_cast":
			var target_pos := Vector2(float(msg.x), float(msg.y))
			var caster_pos := target_pos
			if players.has(msg.source):
				caster_pos = players[msg.source].pos
			var color: Color = ABILITY_COLORS.get(msg.ability, Color.CYAN)
			# A heal on someone else is drawn like a bolt from the caster.
			var kind := str(msg.kind)
			if kind == "heal" and msg.get("target", "") != msg.source:
				kind = "damage"
			if kind == "taunt":   # a red ring on the taunted monster, not on the caster
				_add_effect("aoe", target_pos, target_pos, 1.2, color)
			else:
				_add_effect(kind, caster_pos, target_pos, float(msg.get("range", 1.2)), color)
		"effect_applied":
			var who = monsters.get(msg.target, players.get(msg.target))
			if who != null:
				var k := str(msg.kind)
				_float(EFFECT_LABELS.get(k, k), who.pos + Vector2(0, -0.4), EFFECT_COLORS.get(k, Color.WHITE))
		"monster_ability":
			var from := Vector2(float(msg.fromX), float(msg.fromY))
			var to := Vector2(float(msg.x), float(msg.y))
			if msg.kind == "slam":   # impact: the zone itself was drawn during the wind-up
				_add_effect("aoe", to, to, float(msg.get("range", 2.0)), Color.RED)
				return
			if msg.kind == "charge":
				_add_effect("charge", from, to, 0.0, Color("#d97706"))
			else:
				_add_effect("aoe", to, to, float(msg.get("range", 3.0)), Color("#f59e0b"))
			var monster_name: String = monsters[msg.source].name if monsters.has(msg.source) else "A monster"
			hud.show_notice("%s uses %s!" % [monster_name, msg.name], Color.ORANGE)
		"action_failed":
			hud.show_notice(REASONS.get(msg.reason, "Can't do that"), Color.RED)
		"level_up":
			var who: String = players[msg.id].name if players.has(msg.id) else "Someone"
			hud.show_notice("%s reached level %d!" % [who, int(msg.level)], Color.GOLD)
		"inventory":
			hud.set_inventory(msg.get("bag", []), msg.get("equipment", {}), int(msg.get("bagSize", 16)))
		"item_looted":
			hud.show_notice("You receive %s" % msg.name, GOLD)
		"quests":
			var new_log: Array = msg.get("quests", [])
			if quests_received:
				_announce_quest_changes(quests, new_log)
			quests_received = true
			quests = new_log
			hud.set_quests(quests, _npc_names())
		"quest_completed":
			hud.show_notice("Quest complete: %s  (+%d XP)" % [msg.name, int(msg.xp)], GOLD)
		"party_invite":
			invite_from = msg.from
			hud.show_invite(msg.name)
		"party_declined":
			hud.show_notice("%s declined your invite" % msg.name, Color.ORANGE)
		"party":
			var was_in_party := party_members.size() > 0
			party_leader = str(msg.get("leader", ""))
			party_members = msg.get("members", [])
			if party_members.is_empty() and was_in_party:
				hud.show_notice("You are no longer in a party")
			elif not party_members.is_empty() and not was_in_party:
				hud.show_notice("You joined a party", Color("#86efac"))


## The server sends the whole quest log; we compare it with the previous one
## to tell the player what just happened ("Wolf: 3/5", "quest accepted"...).
func _announce_quest_changes(old_log: Array, new_log: Array) -> void:
	var before := {}
	for q in old_log:
		before[q.id] = q
	for q in new_log:
		var old = before.get(q.id)
		if old == null:
			if q.status == "available":
				hud.show_notice("New quest available from %s: %s" % [_npc_name(q.giver), q.name], GOLD)
			continue
		if old.status != "available" and q.status == "available":
			hud.show_notice("Quest abandoned: %s" % q.name, Color.ORANGE)
			continue   # progress went back to 0: no "Wolf: 0/5" notices
		if old.status == "available" and q.status != "available":
			hud.show_notice("Quest accepted: %s" % q.name, GOLD)
		for i in range(q.objectives.size()):
			var o: Dictionary = q.objectives[i]
			if i < old.objectives.size() and int(o.progress) > int(old.objectives[i].progress):
				hud.show_notice("%s: %d/%d" % [o.name, int(o.progress), int(o.count)], Color("#fde68a"))
		if old.status != "ready" and q.status == "ready":
			hud.show_notice("%s complete! Return to %s" % [q.name, _npc_name(q.giver)], Color("#86efac"))


func _npc_name(id: String) -> String:
	return npcs[id].name if npcs.has(id) else id


func _npc_names() -> Dictionary:
	var names := {}
	for id in npcs:
		names[id] = npcs[id].name
	return names


## What floats above an NPC's head, for THIS player:
##   "?" gold = a quest is ready to turn in,  "!" gold = a new quest to take,
##   "?" grey = a quest in progress.  "" = nothing to do here.
func _npc_marker(npc_id: String) -> Dictionary:
	var marker := {}
	for q in quests:
		if q.giver != npc_id:
			continue
		match str(q.status):
			"ready":
				return {"text": "?", "color": GOLD}   # the most useful info wins
			"available":
				marker = {"text": "!", "color": GOLD}
			"active":
				if marker.is_empty():
					marker = {"text": "?", "color": Color("#9ca3af")}
	return marker


func _close_quest_dialog() -> void:
	talking_to = ""
	hud.hide_quest_dialog()


func _float(text: String, pos: Vector2, color: Color) -> void:
	floaters.append({"text": text, "pos": pos, "age": 0.0, "color": color})


func _add_effect(kind: String, from: Vector2, to: Vector2, radius: float, color: Color) -> void:
	effects.append({
		"kind": kind, "from": from, "to": to, "radius": radius, "age": 0.0,
		"duration": 0.30 if kind == "damage" or kind == "charge" else 0.38,
		"color": color,
	})


## Updates a store (players or monsters) from a list received from the server.
func _sync(store: Dictionary, list: Array, default_color: Color = Color.WHITE) -> void:
	var seen := {}
	for s in list:
		seen[s.id] = true
		var target := Vector2(s.x, s.y)
		if not store.has(s.id):
			store[s.id] = {"id": s.id, "name": s.name, "pos": target, "target": target}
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
		e.aggro = str(s.get("target", ""))     # monsters only: the player it is chasing
		e.effects = s.get("effects", [])       # [{id, kind, remaining}]
		e.elite = bool(s.get("elite", false))  # monsters only
		e.cast = s.get("cast")                 # monsters only: wind-up in progress, or null
		e.color = Color(s.color) if s.has("color") else default_color
	for id in store.keys():
		if not seen.has(id):
			store.erase(id)


func _sync_loot(list: Array) -> void:
	loot.clear()
	for l in list:
		loot[l.id] = {"name": l.name, "pos": Vector2(l.x, l.y)}


## Rows for the HUD party frame, in party order, with live HP.
func _party_rows() -> Array:
	var rows: Array = []
	for id in party_members:
		var p = players.get(id)
		if p == null:
			continue
		rows.append({"name": p.name, "hp": p.hp, "max_hp": p.max_hp, "leader": id == party_leader, "me": id == my_id})
	return rows


# --- Drawing -------------------------------------------------------------

func _draw() -> void:
	# Ground and walls
	draw_rect(Rect2(Vector2.ZERO, Vector2(map_size) * TILE), Color("#2d4a2b"))
	for w in walls:
		draw_rect(Rect2(Vector2(w[0], w[1]) * TILE, Vector2(TILE, TILE)), Color("#5a5a5a"))

	# Danger zones lie on the ground: under everything that moves
	for id in monsters:
		if monsters[id].cast != null:
			_draw_danger_zone(monsters[id].cast)
	for id in loot:
		_draw_loot(loot[id])
	for id in npcs:
		_draw_npc(npcs[id])
	# Monsters first, so players are drawn on top
	for id in monsters:
		_draw_entity(monsters[id], false)
		_draw_aggro_marker(monsters[id])
		if id == target_id:
			_draw_outline(monsters[id], Color.YELLOW)
	for id in players:
		_draw_entity(players[id], id == my_id)
		if id == target_id and id != my_id:
			_draw_outline(players[id], Color("#4ade80"))
	for fx in effects:
		_draw_effect(fx)
	for f in floaters:
		var t: float = f.age / FLOAT_DURATION
		var pos: Vector2 = f.pos * TILE + Vector2(-6, -24 - t * 30)
		var c: Color = f.color
		c.a = 1.0 - t
		draw_string(ThemeDB.fallback_font, pos, f.text, HORIZONTAL_ALIGNMENT_LEFT, -1, 16, c)


## A telegraphed attack: the outline shows where it will hit, the inner disc
## grows and touches the outline at the moment of impact. Get out before that!
func _draw_danger_zone(cast: Dictionary) -> void:
	var center := Vector2(float(cast.x), float(cast.y)) * TILE
	var radius := float(cast.radius) * TILE
	var progress := clampf(1.0 - float(cast.remaining) / maxf(float(cast.duration), 0.01), 0.0, 1.0)
	draw_circle(center, radius, Color(0.94, 0.27, 0.27, 0.18))
	draw_circle(center, radius * progress, Color(0.94, 0.27, 0.27, 0.35))
	draw_arc(center, radius, 0.0, TAU, 48, Color(1.0, 0.3, 0.3, 0.9), 2.0)
	draw_string(ThemeDB.fallback_font, center + Vector2(-radius, -radius - 6), str(cast.name), HORIZONTAL_ALIGNMENT_CENTER, radius * 2.0, 14, Color("#fca5a5"))


func _entity_size(e: Dictionary) -> Vector2:
	# Elites are drawn bigger (their hitbox on the server is the same).
	return Vector2(1.1, 1.1) * TILE if e.get("elite", false) else Vector2(0.8, 0.8) * TILE


func _draw_entity(e: Dictionary, outline: bool) -> void:
	var size := _entity_size(e)
	var top_left: Vector2 = e.pos * TILE - size / 2
	draw_rect(Rect2(top_left, size), e.color)
	_draw_status(e, top_left, size)
	if e.get("elite", false):
		draw_rect(Rect2(top_left, size), GOLD, false, 2.0)
	if outline:
		draw_rect(Rect2(top_left, size), Color.WHITE, false, 2.0)
	_draw_health_bar(top_left, size.x, e.hp, e.max_hp)
	var label: String = e.name
	if e.level > 0:
		label += " (%d)" % e.level
	var label_color := Color.WHITE
	if e.get("elite", false):
		label = "Elite " + label
		label_color = GOLD
	elif party_members.has(e.id) and e.id != my_id:
		label_color = Color("#86efac")   # party members' names in green
	draw_string(ThemeDB.fallback_font, top_left + Vector2(0, -10), label, HORIZONTAL_ALIGNMENT_LEFT, -1, 12, label_color)


## Visual cues for buffs/debuffs, so you can read a fight at a glance.
func _draw_status(e: Dictionary, top_left: Vector2, size: Vector2) -> void:
	var center: Vector2 = top_left + size / 2
	for fx in e.get("effects", []):
		match str(fx.kind):
			"slow":   # icy blue tint
				draw_rect(Rect2(top_left, size), Color(0.38, 0.65, 0.98, 0.45))
			"shield": # bubble around the entity
				draw_arc(center, size.x * 0.8, 0.0, TAU, 32, EFFECT_COLORS.shield, 2.0)
			"dot":    # flickering ember on the shoulder
				var flicker := 0.7 + 0.3 * sin(Time.get_ticks_msec() / 80.0)
				draw_circle(top_left + Vector2(size.x, 0), 4.0, Color(1.0, 0.42, 0.17, flicker))
			"stun":   # three little stars spinning above the head
				var t := Time.get_ticks_msec() / 300.0
				for i in 3:
					var a := t + i * TAU / 3.0
					draw_circle(center + Vector2(cos(a) * 10, -size.y * 0.75 + sin(a) * 3), 3.0, EFFECT_COLORS.stun)


func _draw_npc(n: Dictionary) -> void:
	var center: Vector2 = n.pos * TILE
	var r := 0.42 * TILE
	draw_circle(center, r, NPC_COLOR)                     # round = friendly
	draw_arc(center, r, 0.0, TAU, 24, Color.WHITE, 1.5)
	var font := ThemeDB.fallback_font
	draw_string(font, center + Vector2(-r, -r - 6), n.name, HORIZONTAL_ALIGNMENT_LEFT, -1, 12, NPC_COLOR)
	var marker := _npc_marker(n.id)
	if not marker.is_empty():
		# A gentle bob so quest givers catch the eye.
		var bob := sin(Time.get_ticks_msec() / 250.0) * 2.0
		draw_string(font, center + Vector2(-5, -r - 22 + bob), marker.text, HORIZONTAL_ALIGNMENT_LEFT, -1, 22, marker.color)


func _draw_loot(l: Dictionary) -> void:
	var size := Vector2(0.4, 0.4) * TILE
	var top_left: Vector2 = l.pos * TILE - size / 2
	draw_rect(Rect2(top_left, size), Color("#92400e"))
	draw_rect(Rect2(top_left, size), GOLD, false, 1.5)
	draw_string(ThemeDB.fallback_font, top_left + Vector2(-8, -4), l.name, HORIZONTAL_ALIGNMENT_LEFT, -1, 10, GOLD)


func _draw_health_bar(top_left: Vector2, width: float, hp: int, max_hp: int) -> void:
	if max_hp <= 0:
		return
	var bar_pos := top_left + Vector2(0, -6)
	draw_rect(Rect2(bar_pos, Vector2(width, 4)), Color("#400000"))       # background: missing health
	var ratio := clampf(float(hp) / float(max_hp), 0.0, 1.0)
	draw_rect(Rect2(bar_pos, Vector2(width * ratio, 4)), Color("#3cb44b")) # green: remaining health


func _draw_effect(fx: Dictionary) -> void:
	var t: float = clampf(fx.age / fx.duration, 0.0, 1.0)
	var c: Color = fx.color
	if fx.kind == "damage":
		c.a = 1.0 - t
		var a: Vector2 = fx.from * TILE
		var b: Vector2 = fx.to * TILE
		draw_line(a, b, c, 4.0)
		draw_circle(b, (0.35 + t * 0.4) * TILE, Color(c.r, c.g, c.b, (1.0 - t) * 0.6))
	elif fx.kind == "charge":
		c.a = 1.0 - t
		draw_line(fx.from * TILE, fx.to * TILE, c, 10.0 * (1.0 - t))   # dust trail
	else:
		var max_r: float = maxf(fx.radius, 1.1) * TILE
		var r: float = max_r * (0.25 + 0.75 * t)
		var center: Vector2 = fx.from * TILE
		draw_circle(center, r, Color(c.r, c.g, c.b, (1.0 - t) * 0.22))
		draw_arc(center, r, 0.0, TAU, 32, Color(c.r, c.g, c.b, 1.0 - t), 3.0)


func _draw_outline(e: Dictionary, color: Color) -> void:
	var size := _entity_size(e)
	draw_rect(Rect2(e.pos * TILE - size / 2, size), color, false, 2.0)


## Draws a "!" above a monster that is chasing someone: red when it is
## chasing you, orange when it is chasing another player.
func _draw_aggro_marker(m: Dictionary) -> void:
	if m.aggro == "":
		return
	var color := Color.RED if m.aggro == my_id else Color.ORANGE
	var pos: Vector2 = m.pos * TILE + Vector2(-4, -_entity_size(m).y / 2 - 22)
	draw_string(ThemeDB.fallback_font, pos, "!", HORIZONTAL_ALIGNMENT_LEFT, -1, 20, color)


# --- Input ---------------------------------------------------------------

func _unhandled_input(event: InputEvent) -> void:
	if not joined:
		return
	if event is InputEventMouseButton and event.pressed and event.button_index == MOUSE_BUTTON_LEFT:
		_click(get_global_mouse_position() / TILE)
	elif event is InputEventKey and event.pressed and not event.echo:
		match event.keycode:
			KEY_1, KEY_2, KEY_3, KEY_4, KEY_5, KEY_6, KEY_7, KEY_8, KEY_9:
				_trigger_slot(event.keycode - KEY_1)
			KEY_I:
				hud.toggle_inventory()
			KEY_P:
				_invite_target()
			KEY_Y:
				if invite_from != "":
					_answer_invite(true)
			KEY_N:
				if invite_from != "":
					_answer_invite(false)
			KEY_ESCAPE:
				if talking_to != "":
					_close_quest_dialog()
				else:
					target_id = ""


## Left click priority: a monster (combat first), then an NPC (talk), then a
## loot bag (pick it up), then a player (select them for heals or a party invite).
func _click(at: Vector2) -> void:
	var monster := _closest(monsters, at)
	if monster != "":
		target_id = monster
		return
	var npc := _closest(npcs, at)
	if npc != "":
		_talk_to(npc)
		return
	for id in loot:
		if loot[id].pos.distance_to(at) <= CLICK_RADIUS:
			_send("pickup", {"loot": id})   # the server checks the range
			return
	target_id = _closest(players, at)


func _closest(store: Dictionary, at: Vector2) -> String:
	for id in store:
		if store[id].pos.distance_to(at) <= CLICK_RADIUS:
			return id
	return ""


func _talk_to(npc_id: String) -> void:
	var npc: Dictionary = npcs[npc_id]
	if players.has(my_id) and players[my_id].pos.distance_to(npc.pos) > QUEST_RANGE:
		hud.show_notice("Move closer to %s" % npc.name, Color.ORANGE)
		return
	talking_to = npc_id
	hud.show_quest_dialog(npc_id, npc.name)


func _invite_target() -> void:
	if not players.has(target_id) or target_id == my_id:
		hud.show_notice("Click a player first, then press P to invite", Color.ORANGE)
		return
	_send("party_invite", {"target": target_id})
	hud.show_notice("Invited %s to your party" % players[target_id].name)


func _answer_invite(accepted: bool) -> void:
	_send("party_accept" if accepted else "party_decline")
	invite_from = ""
	hud.hide_invite()


func _trigger_slot(slot: int) -> void:
	if not joined or slot < 0 or slot >= abilities.size():
		return
	var ab: Dictionary = abilities[slot]
	if ab.id == "attack":
		if not monsters.has(target_id):
			hud.show_notice("Select a monster first", Color.ORANGE)
			return
		_send("attack", {"target": target_id})
		return
	match str(ab.kind):
		"damage", "taunt":
			if not monsters.has(target_id):
				hud.show_notice("Select a monster first", Color.ORANGE)
				return
			_send("cast", {"ability": ab.id, "target": target_id})
		"heal":
			# Heal the selected player, or yourself if no player is selected.
			var heal_target := target_id if players.has(target_id) else my_id
			_send("cast", {"ability": ab.id, "target": heal_target})
		_:
			_send("cast", {"ability": ab.id})   # aoe and buffs need no target
