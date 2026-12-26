extends Node
func _ready() -> void:
	get_tree().create_timer(170.0).timeout.connect(get_tree().quit)
	print("RES says: ", RenderingServer.get_video_adapter_name(), " | ", RenderingServer.get_video_adapter_api_version(), " | ", OS.get_video_adapter_driver_info())
	var window: Control = ClassDB.instantiate("TelemetryConsentDialog")
	window.hide()
	add_child(window)
	var c := OS.get_environment("T_CASE")
	print("RES outdated at start: ", (window.is_answer_outdated() if window.has_method("is_answer_outdated") else "old engine"))
	if c.begins_with("shot"):
		window.open_for_settings()
		for i in 5:
			await get_tree().process_frame
		await RenderingServer.frame_post_draw
		get_viewport().get_texture().get_image().save_png(OS.get_environment("T_OUT"))
		get_tree().quit()
		return
	if c == "code":
		Engine.get_singleton("Analytics").set_telemetry_consent({"crashes": true, "errors": true, "performance": true, "usage": true})
	elif c.begins_with("window"):
		window.open_dialog()
		await get_tree().process_frame
		window.find_child("AcceptAllButton", true, false).pressed.emit()
	print("RES outdated after: ", (window.is_answer_outdated() if window.has_method("is_answer_outdated") else "old engine"))
	await get_tree().create_timer(float(OS.get_environment("T_SEC"))).timeout
	get_tree().quit()
