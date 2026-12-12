extends CanvasLayer
## The game's interface. main.gd calls these methods; it doesn't touch the nodes.

signal join_requested(player_name: String, player_class: String)
signal ability_triggered(slot: int)

const CLASSES := [
	{"id": "warrior", "label": "Warrior", "summary": "120 HP · 50 Mana"},
	{"id": "mage", "label": "Mage", "summary": "80 HP · 150 Mana"},
]

@onready var notices: VBoxContainer = $MarginContainer/VBoxContainer/Notices
@onready var bars: VBoxContainer = $MarginContainer/VBoxContainer/CenterContainer/Bars
@onready var mana_bar: ProgressBar = $MarginContainer/VBoxContainer/CenterContainer/Bars/ManaBar
@onready var xp_bar: ProgressBar = $MarginContainer/VBoxContainer/CenterContainer/Bars/XPBar

var join_overlay: ColorRect
var name_input: LineEdit
var default_class: String = "warrior"
var status_label: Label
var action_bar: HBoxContainer
var action_slots: Array = []       # [{button, data}]


func _ready() -> void:
	var fill := StyleBoxFlat.new()
	fill.bg_color = Color("#3b82f6")
	mana_bar.add_theme_stylebox_override("fill", fill)

	status_label = Label.new()
	status_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	status_label.mouse_filter = Control.MOUSE_FILTER_IGNORE
	bars.add_child(status_label)
	bars.move_child(status_label, 0)

	action_bar = HBoxContainer.new()
	action_bar.alignment = BoxContainer.ALIGNMENT_CENTER
	action_bar.add_theme_constant_override("separation", 6)
	action_bar.mouse_filter = Control.MOUSE_FILTER_IGNORE
	bars.add_child(action_bar)
	bars.move_child(action_bar, 1)

	_build_join_overlay()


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

	var margin := MarginContainer.new()
	margin.add_theme_constant_override("margin_left", 24)
	margin.add_theme_constant_override("margin_top", 20)
	margin.add_theme_constant_override("margin_right", 24)
	margin.add_theme_constant_override("margin_bottom", 24)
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


func set_player_info(player_name: String, player_class: String, level: int) -> void:
	if player_class != "":
		status_label.text = "%s · %s · Lv %d" % [player_name, player_class.capitalize(), level]
	else:
		status_label.text = "%s · Lv %d" % [player_name, level]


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
		if rng > 0.0:
			btn.tooltip_text = "%s [%d]\n%d Mana · %.1fs CD · Range %.1f" % [ab.name, hotkey, mana_cost, cd, rng]
		else:
			btn.tooltip_text = "%s [%d]\n%d Mana · %.1fs CD" % [ab.name, hotkey, mana_cost, cd]
		var slot_idx := i
		btn.pressed.connect(func(): ability_triggered.emit(slot_idx))
		action_bar.add_child(btn)
		action_slots.append({"button": btn, "data": ab, "hotkey": hotkey})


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
