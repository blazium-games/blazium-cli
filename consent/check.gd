extends Node

# Runtime regression for https://github.com/blazium-games/blazium/pull/1106
# No saved answers. Only the exposed edges of the modal receive pointer events.
var dialog := TelemetryConsentDialog.new()
var game_clicks := 0
var blocked_clicks := 0
var failures := 0
var output := ""
var bright := 0.0


func _unhandled_input(event: InputEvent) -> void:
	if event is InputEventMouseButton and event.pressed:
		game_clicks += 1


func _on_backdrop(event: InputEvent) -> void:
	if event is InputEventMouseButton and event.pressed:
		blocked_clicks += 1


func _click(point: Vector2) -> void:
	for down in [true, false]:
		var event := InputEventMouseButton.new()
		event.position = point
		event.global_position = point
		event.button_index = MOUSE_BUTTON_LEFT
		event.pressed = down
		event.button_mask = MOUSE_BUTTON_MASK_LEFT if down else 0
		get_viewport().push_input(event, true)


func _check(ok: bool, description: String) -> void:
	if not ok:
		failures += 1
		printerr("FAIL ", description)


func _bounds(item: Control) -> Rect2:
	return item.get_global_transform_with_canvas() * Rect2(Vector2.ZERO, item.size)


func _frame(label: String) -> Image:
	for i in 4:
		await get_tree().process_frame
	await RenderingServer.frame_post_draw
	var image := get_viewport().get_texture().get_image()
	_check(image.save_png(output.path_join(label + ".png")) == OK, label + " screenshot")
	return image


func _modal(label: String, area: Rect2) -> void:
	var image: Image = await _frame(label)
	var backdrop := dialog.get_node("Backdrop") as ColorRect
	var panel := dialog.get_node("Center/Panel") as Control
	var rect := _bounds(dialog)
	print(label, " expected=", area, " dialog=", rect, " backdrop=", _bounds(backdrop))
	for bounds in [rect, _bounds(backdrop)]:
		_check(bounds.position.distance_to(area.position) < 0.1 and
				bounds.end.distance_to(area.end) < 0.1, label + " coverage")
	_check(area.get_center().distance_to(_bounds(panel).get_center()) < 2.0, label + " centered")
	var before := game_clicks
	var hits := blocked_clicks
	for x in [area.position.x + 12, area.end.x - 12]:
		for y in [area.position.y + 12, area.end.y - 12]:
			var point := Vector2(x, y)
			var light := image.get_pixelv(Vector2i(point)).get_luminance()
			_check(light > 0.01 and light < bright * 0.8, label + " dim at " + str(point))
			if not _bounds(panel).has_point(point):
				_click(point)
	_check(blocked_clicks - hits == 4 and game_clicks == before, label + " blocked four clicks")


func _ready() -> void:
	output = OS.get_cmdline_user_args()[0]
	var field := ColorRect.new()
	field.position = Vector2(-4096, -4096)
	field.size = Vector2(8192, 8192)
	field.color = Color(0.45, 0.85, 1.0)
	field.mouse_filter = Control.MOUSE_FILTER_IGNORE
	add_child(field)
	var level := Node2D.new()
	level.position = Vector2(300, 200)
	level.scale = Vector2(2, 2)
	add_child(level)
	var camera := Camera2D.new()
	add_child(camera)
	camera.make_current()
	var view := get_viewport()
	var area := view.get_visible_rect()
	camera.position = area.get_center()
	camera.force_update_scroll()
	var clear: Image = await _frame("baseline")
	var corner := Vector2(12, 12)
	bright = clear.get_pixelv(Vector2i(corner)).get_luminance()
	_check(bright > 0.5, "bright game baseline")
	_click(corner)
	_check(game_clicks == 1, "game input before opening")
	level.add_child(dialog)
	var backdrop := dialog.get_node("Backdrop") as ColorRect
	backdrop.gui_input.connect(_on_backdrop)
	dialog.open_dialog(false)
	await _modal("node2d", area)
	camera.position += Vector2(380, 240)
	camera.zoom = Vector2(1.5, 1.5)
	camera.force_update_scroll()
	await _modal("moved-zoomed", area)
	_check(view.canvas_transform.get_scale().is_equal_approx(camera.zoom) and
			view.canvas_transform.origin.length() > 100, "camera changed the canvas")
	level.remove_child(dialog)
	add_child(dialog)
	await _modal("plain-node", area)
	remove_child(dialog)
	camera.position = area.get_center()
	camera.zoom = Vector2.ONE
	camera.force_update_scroll()
	var holder := Control.new()
	holder.position = Vector2(152, 90)
	holder.size = Vector2(720, 540)
	add_child(holder)
	holder.add_child(dialog)
	await _modal("sized-control", Rect2(holder.position, holder.size))
	_check(not dialog.top_level and dialog.scale.is_equal_approx(Vector2.ONE), "parent restored")
	_click(corner)
	_check(game_clicks == 2, "outside holder reaches game")
	dialog.hide()
	holder.hide()
	_click(area.get_center())
	_check(game_clicks == 3, "game input after closing")
	print("Game clicks=", game_clicks, " backdrop clicks=", blocked_clicks, " failures=", failures)
	if failures == 0:
		print("PASS consent viewport")
	get_tree().quit(0 if failures == 0 else 1)
