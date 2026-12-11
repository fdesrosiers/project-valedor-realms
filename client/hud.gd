extends CanvasLayer
## The game's interface. main.gd calls these methods; it doesn't touch the nodes.

@onready var notices: VBoxContainer = $MarginContainer/VBoxContainer/Notices
@onready var xp_bar: ProgressBar = $MarginContainer/VBoxContainer/CenterContainer/XPBar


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
