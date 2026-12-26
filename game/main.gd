extends Node
func _ready() -> void:
	var mode := OS.get_environment("MODE")
	print("game started, mode ", mode)
	var cr = Engine.get_singleton("CrashReporter")
	print("breakpad ", cr.is_breakpad_enabled(), " dir ", cr.get_crash_directory(), " pending ", cr.get_pending_reports().size())
	if cr.has_method("add_breadcrumb"):
		cr.add_breadcrumb("before the crash")
	if cr.has_method("set_tag"):
		cr.set_tag("level", "three")
	if mode.begins_with("say-"):
		var answer := mode.trim_prefix("say-")
		var file := FileAccess.open("user://telemetry_consent.json", FileAccess.WRITE)
		file.store_string(JSON.stringify({"version": 1, "decided": true, "crashes": answer, "errors": answer}))
		file.close()
		print("saved answer ", answer)
		get_tree().quit()
		return
	await get_tree().create_timer(2.0).timeout
	match mode:
		"crash": cr.induce_crash()
		"crash-late":
			var second := Thread.new()
			second.start(func(): OS.delay_msec(6500); OS.crash("second"))
			OS.delay_msec(200)
			cr.induce_crash()
		"abort": OS.crash("on purpose")
		"thread":
			var t := Thread.new()
			t.start(func(): cr.induce_crash())
		"dump": print("manual ", cr.write_minidump())
		"child":
			OS.set_environment("MODE", "crash")
			var pid := OS.create_process(OS.get_executable_path(), ["--headless"])
			await get_tree().create_timer(8.0).timeout
			print("child running: ", OS.is_process_running(pid), ", the game goes on")
		"hang": OS.delay_msec(15000)
	await get_tree().create_timer(4.0).timeout
	print("pending at the end ", cr.get_pending_reports().size())
	get_tree().quit()
