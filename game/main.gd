extends Node
# Started by play.py. T_CASE says what the player does, T_SEC how long the game stays open.
# In every case the game sends marked events, before and after the answer.
func _ready() -> void:
	var c := OS.get_environment("T_CASE")
	var analytics: Object = Engine.get_singleton("Analytics")
	print("RES renderer: ", RenderingServer.get_video_adapter_name(), " | debug: ", OS.is_debug_build(), " | editor: ", OS.has_feature("editor"))
	var window: Control = ClassDB.instantiate("TelemetryConsentDialog")
	window.hide()
	add_child(window)
	analytics.track("mark_before", {"mark": c + "-before"})
	await get_tree().create_timer(3.0).timeout
	var press: String = {"yes": "AcceptAllButton", "killed": "AcceptAllButton", "no": "DeclineAllButton", "usage_no": "SaveButton"}.get(c, "")
	if c == "code":
		analytics.set_telemetry_consent({"crashes": true, "errors": true, "performance": true, "usage": true})
	if press != "":
		window.open_dialog()
		for i in 3:
			await get_tree().process_frame
		if c == "usage_no":
			for toggle in window.find_children("*Toggle", "BaseButton", true, false):
				toggle.button_pressed = not String(toggle.name).to_lower().begins_with("usage")
		# A real click where the button is, so this also shows that a player can reach it.
		var at: Vector2 = window.find_child(press, true, false).get_global_rect().get_center()
		for down in [true, false]:
			var click := InputEventMouseButton.new()
			click.button_index = MOUSE_BUTTON_LEFT
			click.pressed = down
			click.position = at
			click.global_position = at
			Input.parse_input_event(click)
			for i in 2:
				await get_tree().process_frame
		print("RES window closed by the click: ", not window.is_visible_in_tree(), " answers: ", analytics.get_telemetry_consent())
	for i in 2:
		analytics.track("mark_after", {"mark": "%s-%d" % [c, i + 1]})
	await get_tree().create_timer(float(OS.get_environment("T_SEC"))).timeout
	print("RES ends normally")
	get_tree().quit()
