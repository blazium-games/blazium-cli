extends Node
# Real mouse events at the place of the button, as a player makes them.
func _press(window: Control, button: String) -> void:
	for i in 10: await get_tree().process_frame
	var b: Button = window.find_child(button, true, false)
	for down in [true, false]:
		var e := InputEventMouseButton.new()
		e.button_index = MOUSE_BUTTON_LEFT
		e.pressed = down
		e.position = b.get_global_rect().get_center()
		e.global_position = e.position
		Input.parse_input_event(e)
		await get_tree().process_frame
		await get_tree().process_frame
	print("window still open ", window.visible)
func _ready() -> void:
	var a = Engine.get_singleton("Analytics")
	var cr = Engine.get_singleton("CrashReporter")
	print("start consent ", a.get_consent(), " pending ", cr.get_pending_reports().size())
	cr.upload_succeeded.connect(func(id, code): print("sent ", id, " ", code))
	cr.upload_failed.connect(func(id, m, code): print("failed ", id, " ", m, " ", code))
	a.flush_failed.connect(func(m): print("flush failed ", m))
	var button := OS.get_environment("BUTTON")
	if button:
		var w = ClassDB.instantiate("TelemetryConsentDialog")
		w.hide()
		add_child(w)
		w.open_dialog()
		await _press(w, button)
		print("answer outdated ", w.is_answer_outdated(), " ", a.get_telemetry_consent())
	print("session ", a.get_session_id(), " install ", a.get_install_id())
	await get_tree().create_timer(float(OS.get_environment("SECONDS"))).timeout
	print("session at the end ", a.get_session_id())
	if OS.get_environment("CRASH"): cr.induce_crash()
	get_tree().quit()
