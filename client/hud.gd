extends CanvasLayer
## The game's interface. main.gd calls these methods; it doesn't touch the nodes.
## Dynamic widgets are built in code (not in hud.tscn) to keep the scene simple.

signal join_requested(player_name: String, player_class: String)
signal ability_triggered(slot: int)
signal invite_answered(accepted: bool)
signal item_used(index: int)
signal item_unequipped(slot: String)
signal party_leave_requested

const CLASSES := [
	{"id": "warrior", "label": "Warrior", "summary": "120 HP · 50 Mana"},
	{"id": "mage", "label": "Mage", "summary": "80 HP · 150 Mana"},
]
const EQUIP_SLOTS := ["weapon", "armor", "trinket"]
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
	name_input.placeholder_text = "Hero name (optional)"
	name_input.text_submitted.connect(func(_text: String): _submit_join(default_class))
	box.add_child(name_input)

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


func show_join(initial_name: String, initial_class: String) -> void:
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
	inventory_panel.position = Vector2(900, 110)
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
	return btn


func _item_tooltip(item: Dictionary) -> String:
	var lines: Array = [str(item.name), str(item.slot).capitalize()]
	if int(item.get("attack", 0)) > 0: lines.append("+%d Attack" % int(item.attack))
	if int(item.get("bonusHp", 0)) > 0: lines.append("+%d Max HP" % int(item.bonusHp))
	if int(item.get("bonusMana", 0)) > 0: lines.append("+%d Max Mana" % int(item.bonusMana))
	if int(item.get("heal", 0)) > 0: lines.append("Restores %d HP" % int(item.heal))
	if int(item.get("restoreMana", 0)) > 0: lines.append("Restores %d Mana" % int(item.restoreMana))
	return "\n".join(PackedStringArray(lines))


func _margin(h: int, v: int) -> MarginContainer:
	var margin := MarginContainer.new()
	margin.add_theme_constant_override("margin_left", h)
	margin.add_theme_constant_override("margin_right", h)
	margin.add_theme_constant_override("margin_top", v)
	margin.add_theme_constant_override("margin_bottom", v)
	return margin
