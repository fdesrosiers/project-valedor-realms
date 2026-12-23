extends CanvasLayer
## The game's interface. main.gd calls these methods; it doesn't touch the nodes.
## Dynamic widgets are built in code (not in hud.tscn) to keep the scene simple.

signal join_requested(player_name: String, player_class: String)
signal ability_triggered(slot: int)
signal invite_answered(accepted: bool)
signal item_used(index: int)
signal item_unequipped(slot: String)
signal party_leave_requested
signal quest_accept_requested(quest_id: String)
signal quest_complete_requested(quest_id: String)
signal quest_abandon_requested(quest_id: String)
signal quest_dialog_closed

const CLASSES := [
	{"id": "warrior", "label": "Warrior", "summary": "120 HP · 50 Mana"},
	{"id": "mage", "label": "Mage", "summary": "80 HP · 150 Mana"},
]
const EQUIP_SLOTS := ["weapon", "armor", "trinket"]
const GOLD_TEXT := Color("#facc15")
const DONE_TEXT := Color("#86efac")
const EFFECT_COLORS := {
	"slow": Color("#60a5fa"),
	"dot": Color("#ff6b2b"),
	"shield": Color("#67e8f9"),
	"stun": Color("#fde047"),
}

@onready var notices: VBoxContainer = $MarginContainer/VBoxContainer/Notices
@onready var bars: VBoxContainer = $MarginContainer/VBoxContainer/CenterContainer/Bars
@onready var mana_bar: ProgressBar = $MarginContainer/VBoxContainer/CenterContainer/Bars/ManaBar
@onready var xp_bar: ProgressBar = $MarginContainer/VBoxContainer/CenterContainer/Bars/XPBar

var join_overlay: ColorRect
var name_input: LineEdit
var join_error: Label
var default_class: String = "warrior"
var status_label: Label
var effects_label: RichTextLabel
var action_bar: HBoxContainer
var action_slots: Array = []       # [{button, data}]

var party_panel: PanelContainer
var party_rows: VBoxContainer
var party_signature := ""          # member names last built, to rebuild only on change
var party_bars: Array = []         # [ProgressBar] in row order

var invite_panel: PanelContainer
var invite_label: Label

var inventory_panel: PanelContainer
var equip_box: VBoxContainer
var bag_grid: GridContainer
var bag_title: Label

var region_box: VBoxContainer
var region_title: Label
var region_subtitle: Label
var region_tween: Tween

var boss_panel: PanelContainer
var boss_label: Label
var boss_bar: ProgressBar

var quest_tracker: PanelContainer
var tracker_rows: VBoxContainer
var quest_dialog: PanelContainer
var dialog_title: Label
var dialog_rows: VBoxContainer
var dialog_npc := ""               # NPC whose dialog is open ("" = closed)
var quest_log: Array = []          # last quest log from the server
var npc_names := {}                # npc id -> name
var abandon_confirm: ConfirmationDialog
var abandon_quest_id := ""         # quest waiting for the player's confirmation


func _ready() -> void:
	var fill := StyleBoxFlat.new()
	fill.bg_color = Color("#3b82f6")
	mana_bar.add_theme_stylebox_override("fill", fill)

	status_label = Label.new()
	status_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	status_label.mouse_filter = Control.MOUSE_FILTER_IGNORE
	bars.add_child(status_label)
	bars.move_child(status_label, 0)

	# Active buffs/debuffs, one colored line above the action bar.
	effects_label = RichTextLabel.new()
	effects_label.bbcode_enabled = true
	effects_label.fit_content = true
	effects_label.scroll_active = false
	effects_label.custom_minimum_size = Vector2(400, 0)
	effects_label.mouse_filter = Control.MOUSE_FILTER_IGNORE
	bars.add_child(effects_label)
	bars.move_child(effects_label, 1)

	action_bar = HBoxContainer.new()
	action_bar.alignment = BoxContainer.ALIGNMENT_CENTER
	action_bar.add_theme_constant_override("separation", 6)
	action_bar.mouse_filter = Control.MOUSE_FILTER_IGNORE
	bars.add_child(action_bar)
	bars.move_child(action_bar, 2)

	_build_party_panel()
	_build_invite_panel()
	_build_inventory_panel()
	_build_region_banner()
	_build_boss_bar()
	_build_quest_tracker()
	_build_quest_dialog()
	_build_abandon_confirm()
	_build_join_overlay()


# --- Join overlay --------------------------------------------------------

func _build_join_overlay() -> void:
	join_overlay = ColorRect.new()
	join_overlay.color = Color(0.0, 0.0, 0.0, 0.72)
	join_overlay.set_anchors_preset(Control.PRESET_FULL_RECT)
	join_overlay.visible = false
	add_child(join_overlay)

	var center := CenterContainer.new()
	center.set_anchors_preset(Control.PRESET_FULL_RECT)
	join_overlay.add_child(center)

	var panel := PanelContainer.new()
	center.add_child(panel)

	var margin := _margin(24, 20)
	panel.add_child(margin)

	var box := VBoxContainer.new()
	box.add_theme_constant_override("separation", 12)
	margin.add_child(box)

	var title := Label.new()
	title.text = "Choose your class"
	title.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	box.add_child(title)

	name_input = LineEdit.new()
	name_input.placeholder_text = "Hero name (needed to save your progress)"
	name_input.max_length = 16   # same as the server
	name_input.custom_minimum_size = Vector2(330, 0)
	name_input.text_submitted.connect(func(_text: String): _submit_join(default_class))
	box.add_child(name_input)

	join_error = Label.new()   # why the last attempt was refused
	join_error.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	join_error.add_theme_color_override("font_color", Color("#f87171"))
	join_error.visible = false
	box.add_child(join_error)

	var buttons := HBoxContainer.new()
	buttons.add_theme_constant_override("separation", 12)
	box.add_child(buttons)

	for c in CLASSES:
		var btn := Button.new()
		btn.text = "%s\n%s" % [c.label, c.summary]
		btn.custom_minimum_size = Vector2(160, 64)
		var class_id: String = c.id
		btn.pressed.connect(func(): _submit_join(class_id))
		buttons.add_child(btn)


func _submit_join(chosen_class: String) -> void:
	join_requested.emit(name_input.text.strip_edges(), chosen_class)


func show_join(initial_name: String, initial_class: String, error: String = "") -> void:
	join_error.text = error
	join_error.visible = error != ""
	name_input.text = initial_name
	default_class = initial_class if initial_class != "" else "warrior"
	bars.visible = false
	join_overlay.visible = true
	name_input.grab_focus()


func hide_join() -> void:
	name_input.release_focus()
	join_overlay.visible = false
	bars.visible = true


# --- Status, action bar, bars -------------------------------------------

func set_player_info(player_name: String, player_class: String, level: int) -> void:
	if player_class != "":
		status_label.text = "%s · %s · Lv %d" % [player_name, player_class.capitalize(), level]
	else:
		status_label.text = "%s · Lv %d" % [player_name, level]


## effects: [{id, kind, remaining}] as sent by the server.
func set_effects(effects: Array) -> void:
	var parts: Array = []
	for fx in effects:
		var color: Color = EFFECT_COLORS.get(str(fx.kind), Color.WHITE)
		parts.append("[color=#%s]%s %.0fs[/color]" % [color.to_html(false), str(fx.id).capitalize(), ceil(float(fx.remaining))])
	effects_label.text = "[center]%s[/center]" % "  ·  ".join(PackedStringArray(parts))


func set_abilities(slots: Array) -> void:
	for child in action_bar.get_children():
		child.queue_free()
	action_slots.clear()

	for i in range(slots.size()):
		var ab: Dictionary = slots[i]
		var btn := Button.new()
		btn.custom_minimum_size = Vector2(96, 54)
		btn.focus_mode = Control.FOCUS_NONE
		var hotkey := i + 1
		var mana_cost := int(ab.get("manaCost", 0))
		var cd := float(ab.get("cooldown", 0.0))
		var rng := float(ab.get("range", 0.0))
		var cost_text := "%d MP" % mana_cost if mana_cost > 0 else "Melee"
		btn.text = "[%d] %s\n%s" % [hotkey, ab.name, cost_text]
		var tip := "%s [%d]\n%d Mana · %.1fs CD" % [ab.name, hotkey, mana_cost, cd]
		if rng > 0.0:
			tip += " · Range %.1f" % rng
		if str(ab.get("kind", "")) == "taunt":
			tip += "\nForces the monster to attack you"
		var fx = ab.get("effect")
		if fx is Dictionary:
			tip += "\n" + _effect_text(fx)
		btn.tooltip_text = tip
		var slot_idx := i
		btn.pressed.connect(func(): ability_triggered.emit(slot_idx))
		action_bar.add_child(btn)
		action_slots.append({"button": btn, "data": ab, "hotkey": hotkey})

	# Bag button at the end of the bar (same as pressing I).
	var bag_btn := Button.new()
	bag_btn.text = "Bag\n[I]"
	bag_btn.custom_minimum_size = Vector2(54, 54)
	bag_btn.focus_mode = Control.FOCUS_NONE
	bag_btn.pressed.connect(toggle_inventory)
	action_bar.add_child(bag_btn)


func _effect_text(fx: Dictionary) -> String:
	var d := float(fx.get("duration", 0.0))
	var m := float(fx.get("magnitude", 0.0))
	match str(fx.get("kind", "")):
		"slow": return "Slows by %d%% for %.0fs" % [int(m * 100), d]
		"dot": return "Burns for %d damage/s for %.0fs" % [int(m), d]
		"shield": return "Absorbs %d%% damage for %.0fs" % [int(m * 100), d]
		"stun": return "Stuns for %.1fs" % d
		"taunt": return "Nobody else can pull it for %.0fs" % d
	return ""


func update_action_bar(mana: int, cooldowns: Dictionary) -> void:
	for entry in action_slots:
		var btn: Button = entry.button
		var ab: Dictionary = entry.data
		var hotkey: int = entry.hotkey
		var mana_cost := int(ab.get("manaCost", 0))
		var rem := float(cooldowns.get(ab.id, 0.0))
		if rem > 0.05:
			btn.text = "[%d] %s\n%.1fs" % [hotkey, ab.name, rem]
			btn.modulate = Color(0.55, 0.55, 0.55, 1.0)
		elif mana_cost > mana:
			btn.text = "[%d] %s\n%d MP" % [hotkey, ab.name, mana_cost]
			btn.modulate = Color(0.45, 0.65, 1.0, 1.0)
		else:
			var cost_text := "%d MP" % mana_cost if mana_cost > 0 else "Melee"
			btn.text = "[%d] %s\n%s" % [hotkey, ab.name, cost_text]
			btn.modulate = Color.WHITE


func set_mana(mana: int, max_mana: int) -> void:
	mana_bar.max_value = max(max_mana, 1)
	mana_bar.value = mana


func set_xp(xp: int, xp_next: int) -> void:
	xp_bar.max_value = max(xp_next, 1)
	xp_bar.value = xp


func show_notice(text: String, color: Color = Color.WHITE) -> void:
	var label := Label.new()
	label.text = text
	label.add_theme_color_override("font_color", color)
	notices.add_child(label)

	await get_tree().create_timer(4.0).timeout

	label.queue_free()


# --- Party frame (left side) --------------------------------------------

func _build_party_panel() -> void:
	party_panel = PanelContainer.new()
	party_panel.position = Vector2(16, 200)   # fixed spot in the 1280x720 window
	party_panel.visible = false
	add_child(party_panel)

	var margin := _margin(10, 8)
	party_panel.add_child(margin)

	var box := VBoxContainer.new()
	margin.add_child(box)

	var title := Label.new()
	title.text = "Party"
	box.add_child(title)

	party_rows = VBoxContainer.new()
	box.add_child(party_rows)

	var leave := Button.new()
	leave.text = "Leave party"
	leave.focus_mode = Control.FOCUS_NONE
	leave.pressed.connect(func(): party_leave_requested.emit())
	box.add_child(leave)


## rows: [{name, hp, max_hp, leader, me}]. Empty hides the frame.
## Nodes are rebuilt only when the member list changes; otherwise we just
## update the HP bars (this is called every frame).
func set_party(rows: Array) -> void:
	party_panel.visible = rows.size() > 0
	var signature := ",".join(PackedStringArray(rows.map(func(r): return "%s%s" % [r.name, "*" if r.leader else ""])))
	if signature != party_signature:
		party_signature = signature
		for child in party_rows.get_children():
			child.queue_free()
		party_bars.clear()
		for r in rows:
			var label := Label.new()
			label.text = ("%s (leader)" % r.name) if r.leader else r.name
			if r.me:
				label.add_theme_color_override("font_color", Color("#86efac"))
			party_rows.add_child(label)
			var bar := ProgressBar.new()
			bar.custom_minimum_size = Vector2(160, 8)
			bar.show_percentage = false
			var fill := StyleBoxFlat.new()
			fill.bg_color = Color("#3cb44b")
			bar.add_theme_stylebox_override("fill", fill)
			bar.mouse_filter = Control.MOUSE_FILTER_IGNORE
			party_rows.add_child(bar)
			party_bars.append(bar)
	for i in range(min(rows.size(), party_bars.size())):
		party_bars[i].max_value = max(int(rows[i].max_hp), 1)
		party_bars[i].value = int(rows[i].hp)


# --- Party invite prompt (top center) ------------------------------------

func _build_invite_panel() -> void:
	invite_panel = PanelContainer.new()
	invite_panel.position = Vector2(470, 70)
	invite_panel.visible = false
	add_child(invite_panel)

	var margin := _margin(14, 10)
	invite_panel.add_child(margin)

	var box := VBoxContainer.new()
	margin.add_child(box)

	invite_label = Label.new()
	box.add_child(invite_label)

	var buttons := HBoxContainer.new()
	buttons.alignment = BoxContainer.ALIGNMENT_CENTER
	box.add_child(buttons)
	for choice in [["Accept [Y]", true], ["Decline [N]", false]]:
		var btn := Button.new()
		btn.text = choice[0]
		btn.focus_mode = Control.FOCUS_NONE
		var accepted: bool = choice[1]
		btn.pressed.connect(func(): invite_answered.emit(accepted))
		buttons.add_child(btn)


func show_invite(from_name: String) -> void:
	invite_label.text = "%s invites you to a party" % from_name
	invite_panel.visible = true


func hide_invite() -> void:
	invite_panel.visible = false


# --- Inventory (right side, toggled with I) ------------------------------

func _build_inventory_panel() -> void:
	inventory_panel = PanelContainer.new()
	inventory_panel.position = Vector2(900, 230)   # below the quest tracker
	inventory_panel.visible = false
	add_child(inventory_panel)

	var margin := _margin(12, 10)
	inventory_panel.add_child(margin)

	var box := VBoxContainer.new()
	box.add_theme_constant_override("separation", 8)
	margin.add_child(box)

	var eq_title := Label.new()
	eq_title.text = "Equipped (click to remove)"
	box.add_child(eq_title)
	equip_box = VBoxContainer.new()
	box.add_child(equip_box)

	bag_title = Label.new()
	box.add_child(bag_title)
	bag_grid = GridContainer.new()
	bag_grid.columns = 4
	box.add_child(bag_grid)


func toggle_inventory() -> void:
	inventory_panel.visible = not inventory_panel.visible


## bag: [item]; equipment: {slot: item}; an item is the server's ItemInfo.
func set_inventory(bag: Array, equipment: Dictionary, bag_size: int) -> void:
	for child in equip_box.get_children():
		child.queue_free()
	for slot in EQUIP_SLOTS:
		var btn := _item_button(equipment.get(slot), slot.capitalize())
		btn.custom_minimum_size = Vector2(260, 28)
		if equipment.has(slot):
			var s: String = slot
			btn.pressed.connect(func(): item_unequipped.emit(s))
		else:
			btn.disabled = true
		equip_box.add_child(btn)

	bag_title.text = "Bag (%d/%d) — click to use or equip" % [bag.size(), bag_size]
	for child in bag_grid.get_children():
		child.queue_free()
	for i in range(bag_size):
		var item = bag[i] if i < bag.size() else null
		var btn := _item_button(item, "")
		btn.custom_minimum_size = Vector2(64, 48)
		if item != null:
			var index := i
			btn.pressed.connect(func(): item_used.emit(index))
		else:
			btn.disabled = true
		bag_grid.add_child(btn)


func _item_button(item, empty_label: String) -> Button:
	var btn := Button.new()
	btn.focus_mode = Control.FOCUS_NONE
	btn.clip_text = true
	if item == null:
		btn.text = empty_label + (": —" if empty_label != "" else "")
		return btn
	btn.text = (empty_label + ": " if empty_label != "" else "") + str(item.name)
	btn.tooltip_text = _item_tooltip(item)
	if str(item.slot) == "consumable":
		btn.modulate = Color("#bbf7d0")
	elif str(item.slot) == "quest":
		btn.modulate = Color("#fde68a")   # quest items: yellowish, like in WoW
	return btn


func _item_tooltip(item: Dictionary) -> String:
	var lines: Array = [str(item.name), "Quest Item" if str(item.slot) == "quest" else str(item.slot).capitalize()]
	if int(item.get("attack", 0)) > 0: lines.append("+%d Attack" % int(item.attack))
	if int(item.get("bonusHp", 0)) > 0: lines.append("+%d Max HP" % int(item.bonusHp))
	if int(item.get("bonusMana", 0)) > 0: lines.append("+%d Max Mana" % int(item.bonusMana))
	if int(item.get("heal", 0)) > 0: lines.append("Restores %d HP" % int(item.heal))
	if int(item.get("restoreMana", 0)) > 0: lines.append("Restores %d Mana" % int(item.restoreMana))
	return "\n".join(PackedStringArray(lines))


# --- Quests: tracker (top right) and NPC dialog (center) ------------------

func _build_region_banner() -> void:
	region_box = VBoxContainer.new()
	region_box.position = Vector2(240, 120)
	region_box.custom_minimum_size = Vector2(800, 0)
	region_box.mouse_filter = Control.MOUSE_FILTER_IGNORE
	region_box.modulate.a = 0.0
	add_child(region_box)
	region_title = _banner_line(44, GOLD_TEXT)
	region_subtitle = _banner_line(18, Color("#dbe7ff"))


func _banner_line(font_size: int, color: Color) -> Label:
	var label := _label("", color)
	label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	label.mouse_filter = Control.MOUSE_FILTER_IGNORE
	label.add_theme_font_size_override("font_size", font_size)
	label.add_theme_color_override("font_outline_color", Color(0, 0, 0, 0.8))
	label.add_theme_constant_override("outline_size", 8)
	region_box.add_child(label)
	return label


## Shows the name of the place we just entered, then fades it out.
func show_region(title: String, subtitle: String) -> void:
	region_title.text = title
	region_subtitle.text = subtitle
	if region_tween != null:
		region_tween.kill()   # entered another place before the last one faded
	region_tween = create_tween()
	region_tween.tween_property(region_box, "modulate:a", 1.0, 0.6)
	region_tween.tween_interval(2.5)
	region_tween.tween_property(region_box, "modulate:a", 0.0, 1.2)


func _build_boss_bar() -> void:
	boss_panel = PanelContainer.new()
	boss_panel.position = Vector2(400, 12)   # top centre of the 1280x720 window
	boss_panel.custom_minimum_size = Vector2(480, 0)
	boss_panel.visible = false
	boss_panel.mouse_filter = Control.MOUSE_FILTER_IGNORE
	add_child(boss_panel)

	var margin := _margin(10, 6)
	margin.mouse_filter = Control.MOUSE_FILTER_IGNORE
	boss_panel.add_child(margin)

	var box := VBoxContainer.new()
	box.mouse_filter = Control.MOUSE_FILTER_IGNORE
	margin.add_child(box)

	boss_label = _label("", GOLD_TEXT)
	boss_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	boss_label.mouse_filter = Control.MOUSE_FILTER_IGNORE
	box.add_child(boss_label)

	boss_bar = ProgressBar.new()
	boss_bar.show_percentage = false
	boss_bar.custom_minimum_size = Vector2(0, 16)
	boss_bar.mouse_filter = Control.MOUSE_FILTER_IGNORE
	var fill := StyleBoxFlat.new()
	fill.bg_color = Color("#b91c1c")
	boss_bar.add_theme_stylebox_override("fill", fill)
	box.add_child(boss_bar)


## boss: a monster ({name, hp, max_hp, phase}), or {} to hide the bar.
func set_boss(boss: Dictionary) -> void:
	boss_panel.visible = not boss.is_empty()
	if boss.is_empty():
		return
	var phase: String = "  ·  " + boss.phase if boss.phase != "" else ""
	boss_label.text = "%s  %d / %d%s" % [boss.name, boss.hp, boss.max_hp, phase]
	boss_label.add_theme_color_override("font_color", Color("#f87171") if phase != "" else GOLD_TEXT)
	boss_bar.max_value = maxi(boss.max_hp, 1)
	boss_bar.value = boss.hp


func _build_quest_tracker() -> void:
	quest_tracker = PanelContainer.new()
	quest_tracker.position = Vector2(1016, 16)
	quest_tracker.custom_minimum_size = Vector2(248, 0)
	quest_tracker.visible = false
	# Purely informative: let clicks go through to the world underneath.
	quest_tracker.mouse_filter = Control.MOUSE_FILTER_IGNORE
	add_child(quest_tracker)

	var margin := _margin(10, 8)
	margin.mouse_filter = Control.MOUSE_FILTER_IGNORE
	quest_tracker.add_child(margin)

	tracker_rows = VBoxContainer.new()
	tracker_rows.mouse_filter = Control.MOUSE_FILTER_IGNORE
	margin.add_child(tracker_rows)


func _build_quest_dialog() -> void:
	quest_dialog = PanelContainer.new()
	quest_dialog.position = Vector2(400, 90)
	quest_dialog.custom_minimum_size = Vector2(480, 0)
	quest_dialog.visible = false
	add_child(quest_dialog)

	var margin := _margin(16, 12)
	quest_dialog.add_child(margin)

	var box := VBoxContainer.new()
	box.add_theme_constant_override("separation", 8)
	margin.add_child(box)

	dialog_title = Label.new()
	dialog_title.add_theme_font_size_override("font_size", 20)
	dialog_title.add_theme_color_override("font_color", Color("#c4b5fd"))
	box.add_child(dialog_title)

	dialog_rows = VBoxContainer.new()
	dialog_rows.add_theme_constant_override("separation", 6)
	box.add_child(dialog_rows)

	var close := Button.new()
	close.text = "Goodbye [Esc]"
	close.focus_mode = Control.FOCUS_NONE
	close.pressed.connect(func():
		hide_quest_dialog()
		quest_dialog_closed.emit())
	box.add_child(close)


## entries: the server's quest log [{id, name, description, giver, status,
## objectives: [{kind, name, count, progress}], rewardXp, rewardItems}].
## Called only when the server sends a new log, so rebuilding is cheap.
func set_quests(entries: Array, names: Dictionary) -> void:
	quest_log = entries
	npc_names = names
	_rebuild_tracker()
	if quest_dialog.visible:
		_rebuild_dialog()


func show_quest_dialog(npc_id: String, npc_name: String) -> void:
	dialog_npc = npc_id
	dialog_title.text = npc_name
	_rebuild_dialog()
	quest_dialog.visible = true


func hide_quest_dialog() -> void:
	dialog_npc = ""
	quest_dialog.visible = false


func _rebuild_tracker() -> void:
	for child in tracker_rows.get_children():
		child.queue_free()
	var shown := 0
	for q in quest_log:
		if q.status != "active" and q.status != "ready":
			continue   # the tracker only follows accepted quests
		shown += 1
		var ready: bool = q.status == "ready"
		# Title row: quest name + a small Abandon button on the right.
		var row := HBoxContainer.new()
		row.mouse_filter = Control.MOUSE_FILTER_IGNORE
		var title := _label(str(q.name), GOLD_TEXT if ready else Color.WHITE)
		title.size_flags_horizontal = Control.SIZE_EXPAND_FILL
		row.add_child(title)
		row.add_child(_abandon_button(q, true))
		tracker_rows.add_child(row)
		for o in q.objectives:
			var done := int(o.progress) >= int(o.count)
			tracker_rows.add_child(_label("  " + _objective_text(o), DONE_TEXT if done else Color("#d1d5db")))
		if ready:
			tracker_rows.add_child(_label("  Return to %s" % npc_names.get(q.giver, "the quest giver"), DONE_TEXT))
	quest_tracker.visible = shown > 0


func _rebuild_dialog() -> void:
	for child in dialog_rows.get_children():
		child.queue_free()
	# Ready quests first (the reason you came back), then new ones, then the rest.
	var order := {"ready": 0, "available": 1, "active": 2}
	var mine: Array = quest_log.filter(func(q): return q.giver == dialog_npc)
	mine.sort_custom(func(a, b): return order.get(a.status, 9) < order.get(b.status, 9))
	if mine.is_empty():
		dialog_rows.add_child(_label("I have nothing for you right now, traveler.", Color("#d1d5db")))
		return
	for q in mine:
		_add_quest_entry(q)


func _add_quest_entry(q: Dictionary) -> void:
	var title := _label(str(q.name), GOLD_TEXT)
	title.add_theme_font_size_override("font_size", 17)
	dialog_rows.add_child(title)

	var desc := _label(str(q.get("description", "")), Color("#e5e7eb"))
	desc.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	desc.custom_minimum_size = Vector2(448, 0)
	dialog_rows.add_child(desc)

	for o in q.objectives:
		dialog_rows.add_child(_label("• " + _objective_text(o), Color("#d1d5db")))

	var rewards: Array = ["%d XP" % int(q.get("rewardXp", 0))]
	for it in q.get("rewardItems", []):
		rewards.append(str(it.name))
	dialog_rows.add_child(_label("Rewards: " + ", ".join(PackedStringArray(rewards)), Color("#fde68a")))

	var btn := Button.new()
	btn.focus_mode = Control.FOCUS_NONE
	var quest_id: String = q.id
	match str(q.status):
		"available":
			btn.text = "Accept quest"
			btn.pressed.connect(func(): quest_accept_requested.emit(quest_id))
		"ready":
			btn.text = "Complete quest"
			btn.modulate = Color("#bbf7d0")
			btn.pressed.connect(func(): quest_complete_requested.emit(quest_id))
		_:
			btn.text = "In progress…"
			btn.disabled = true
	if q.status == "available":
		dialog_rows.add_child(btn)
	else:
		# Accepted quests can also be dropped from here.
		var buttons := HBoxContainer.new()
		buttons.add_theme_constant_override("separation", 8)
		btn.size_flags_horizontal = Control.SIZE_EXPAND_FILL
		buttons.add_child(btn)
		buttons.add_child(_abandon_button(q, false))
		dialog_rows.add_child(buttons)
	dialog_rows.add_child(HSeparator.new())


# --- Abandon (with confirmation) --------------------------------------------

func _build_abandon_confirm() -> void:
	# A real confirmation step: one misclick must not wipe 4/5 wolves.
	abandon_confirm = ConfirmationDialog.new()
	abandon_confirm.title = "Abandon quest"
	abandon_confirm.ok_button_text = "Abandon"
	abandon_confirm.cancel_button_text = "Keep it"
	abandon_confirm.confirmed.connect(func():
		if abandon_quest_id != "":
			quest_abandon_requested.emit(abandon_quest_id)
		abandon_quest_id = "")
	add_child(abandon_confirm)


func _abandon_button(q: Dictionary, small: bool) -> Button:
	var btn := Button.new()
	btn.text = "Abandon"
	btn.focus_mode = Control.FOCUS_NONE
	btn.tooltip_text = "Drop this quest (kill progress is lost, items are kept)"
	btn.modulate = Color("#fca5a5")
	if small:
		btn.flat = true
		btn.add_theme_font_size_override("font_size", 11)
	var quest_id: String = q.id
	var quest_name: String = q.name
	btn.pressed.connect(func(): _ask_abandon(quest_id, quest_name))
	return btn


func _ask_abandon(quest_id: String, quest_name: String) -> void:
	abandon_quest_id = quest_id
	abandon_confirm.dialog_text = "Abandon \"%s\"?\nKill progress will be lost; collected items stay in your bag." % quest_name
	abandon_confirm.popup_centered()


func _objective_text(o: Dictionary) -> String:
	var verb := "slain" if str(o.kind) == "kill" else "collected"
	return "%s %s: %d/%d" % [o.name, verb, int(o.progress), int(o.count)]


func _label(text: String, color: Color) -> Label:
	var label := Label.new()
	label.text = text
	label.add_theme_color_override("font_color", color)
	label.mouse_filter = Control.MOUSE_FILTER_IGNORE
	return label


func _margin(h: int, v: int) -> MarginContainer:
	var margin := MarginContainer.new()
	margin.add_theme_constant_override("margin_left", h)
	margin.add_theme_constant_override("margin_right", h)
	margin.add_theme_constant_override("margin_top", v)
	margin.add_theme_constant_override("margin_bottom", v)
	return margin
