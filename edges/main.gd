extends Node2D
var backs := 0
func say(t: String) -> void: print("EDGE ", t)
func _ready() -> void:
	await get_tree().create_timer(4.0).timeout
	say("window %s screen %s safe %s" % [DisplayServer.window_get_size(), DisplayServer.screen_get_size(), DisplayServer.get_display_safe_area()])
	queue_redraw()
	say("ready")
func _draw() -> void:
	var s := get_viewport_rect().size
	draw_rect(Rect2(Vector2.ZERO, s), Color.DARK_BLUE)
	draw_rect(Rect2(0, 0, s.x, 60), Color.RED)
	draw_rect(Rect2(0, s.y - 60, s.x, 60), Color.GREEN)
func _notification(what: int) -> void:
	if what == NOTIFICATION_WM_GO_BACK_REQUEST:
		backs += 1
		say("goback %d at %d" % [backs, Time.get_ticks_msec()])
func _input(e: InputEvent) -> void:
	if e is InputEventKey and e.pressed: say("key %s at %d" % [e.as_text(), Time.get_ticks_msec()])
	if e is InputEventScreenTouch and e.pressed: say("touch %s" % e.position)
