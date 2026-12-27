extends Node
func _send(id: String) -> void:
	print("asked about freeze ", id)
	# Another report may be on its way.
	while CrashReporter.upload_report(id) == ERR_BUSY:
		await get_tree().create_timer(0.2).timeout
func _ready() -> void:
	var mode := OS.get_environment("MODE")
	printerr("game started, mode ", mode) # written at once in every state
	var cr = CrashReporter # By name: the script loads only when the class exists.
	printerr("available ", CrashReporter.is_available(), " singleton ", Engine.has_singleton("CrashReporter"), " upload mode ", CrashReporter.get_upload_mode())
	print("breakpad ", cr.is_breakpad_enabled(), " pending ", cr.get_pending_reports().size(), " freezes ", cr.get_freeze_reports().size())
	cr.freeze_report_ready.connect(_send)
	cr.upload_succeeded.connect(func(id, code): print("sent ", id, " ", code))
	cr.add_breadcrumb("before the crash")
	cr.set_tag("level", "three")
	var slow := int(OS.get_environment("SLOW")) # The frame that loads for a long time.
	if slow:
		for i in slow:
			await get_tree().process_frame
		printerr("frame ", Engine.get_process_frames() + 1, " is slow")
		OS.delay_msec(8000)
	await get_tree().create_timer(2.0).timeout
	print("last line before the end")
	match mode:
		"crash": cr.induce_crash()
		"abort": OS.crash("on purpose")
		"thread":
			var t := Thread.new()
			t.start(func(): cr.induce_crash())
		"race":
			var t := Thread.new()
			t.start(func(): OS.delay_msec(int(OS.get_environment("AT"))); cr.induce_crash())
			OS.delay_msec(12000)
		"hang": OS.delay_msec(9000)
		"background", "stay": await get_tree().create_timer(40.0).timeout
	await get_tree().create_timer(4.0).timeout
	printerr("pending at the end ", cr.get_pending_reports().size())
	get_tree().quit()
