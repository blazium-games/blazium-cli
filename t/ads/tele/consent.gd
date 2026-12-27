extends Control

func _ready() -> void:
	if not ClassDB.can_instantiate("TelemetryConsentDialog"):
		print("CONSENT class missing")
		get_tree().quit()
		return
	var window: Control = ClassDB.instantiate("TelemetryConsentDialog")
	add_child(window)
	window.show()
	for i in 10:
		await get_tree().process_frame
	var area := get_viewport_rect()
	var ok := true
	for part: String in ["DeclineAllButton", "SaveButton", "AcceptAllButton"]:
		var button: Button = window.find_child(part, true, false)
		if not button.is_visible_in_tree():
			continue
		button.grab_focus()
		for i in 3:
			await get_tree().process_frame
		var place := button.get_global_rect()
		var inside := area.encloses(place)
		print("CONSENT ", part, " ", place, " inside=", inside)
		ok = ok and inside
	print("CONSENT ", "ok" if ok else "FAILED", " window ", area.size)
	get_tree().quit()
