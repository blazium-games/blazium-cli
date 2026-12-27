extends Node2D
# The property debug.back.case: stay, quit (quit on go back), menu (opens and closes a menu), keyboard
var backs := 0
var todo := "stay"
var menu := PopupPanel.new()
func say(t: String) -> void: print("BACK ", t)
func _ready() -> void:
	var out := []
	OS.execute("getprop", ["debug.back.case"], out)
	todo = "".join(out).strip_edges()
	get_tree().quit_on_go_back = todo == "quit"
	menu.size = Vector2i(400, 400)
	add_child(menu)
	await get_tree().create_timer(3.0).timeout
	if todo == "keyboard":
		var line := LineEdit.new()
		line.size = Vector2(600, 80)
		line.position = Vector2(100, 300)
		add_child(line)
		line.grab_focus()
		line.edit()
		await get_tree().create_timer(3.0).timeout
	say("ready %s fullscreen %s keyboard %d" % [todo, DisplayServer.window_get_mode() == DisplayServer.WINDOW_MODE_FULLSCREEN, DisplayServer.virtual_keyboard_get_height()])
func _notification(what: int) -> void:
	if what != NOTIFICATION_WM_GO_BACK_REQUEST: return
	backs += 1
	say("request %d" % backs)
	if todo == "menu":
		if menu.visible: menu.hide()
		else: menu.popup_centered()
		say("menu " + ("open" if menu.visible else "closed"))
	await get_tree().create_timer(0.7).timeout
	say("held %s menu %s" % [Input.is_key_pressed(KEY_BACK), menu.visible])
func _input(e: InputEvent) -> void:
	if e is InputEventKey and e.keycode == KEY_BACK: say("key %s" % ("press" if e.pressed else "release"))
