extends Control
var info := Label.new()
var frames := 0
func _ready() -> void:
	print("TVT start ", Engine.get_version_info().string, " ", OS.get_name(), " touchscreen=", DisplayServer.is_touchscreen_available())
	var box := VBoxContainer.new()
	box.position = Vector2(120, 100)
	box.custom_minimum_size = Vector2(520, 0)
	box.add_theme_constant_override("separation", 24)
	add_child(box)
	info.add_theme_font_size_override("font_size", 40)
	info.text = "Remote test"
	box.add_child(info)
	for text in ["Play", "Options", "Credits"]:
		var b := Button.new()
		b.text = text
		b.add_theme_font_size_override("font_size", 40)
		b.focus_entered.connect(func(): print("TVT focus ", text))
		b.pressed.connect(func(): info.text = "Chosen: " + text; print("TVT pressed ", text))
		box.add_child(b)
	box.get_child(1).grab_focus()
func _process(_d: float) -> void:
	frames += 1
	if frames == 60:
		print("TVT ready")
func _unhandled_input(e: InputEvent) -> void:
	if e.is_action_pressed("ui_cancel"):
		info.text += " / Back"
		print("TVT cancel")
func _notification(what: int) -> void:
	if what == NOTIFICATION_WM_GO_BACK_REQUEST:
		print("TVT back")
