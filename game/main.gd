extends Node
func _send(id: String) -> void:
	print("asked about freeze ", id)
	# Another report may be on its way.
	while Engine.get_singleton("CrashReporter").upload_report(id) == ERR_BUSY:
		await get_tree().create_timer(0.2).timeout
func _ready() -> void:
	var mode := OS.get_environment("MODE")
	print("game started, mode ", mode)
	var cr = Engine.get_singleton("CrashReporter")
	print("breakpad ", cr.is_breakpad_enabled(), " pending ", cr.get_pending_reports().size(), " freezes ", cr.get_freeze_reports().size())
	cr.freeze_report_ready.connect(_send)
	cr.upload_succeeded.connect(func(id, code): print("sent ", id, " ", code))
	cr.add_breadcrumb("before the crash")
	cr.set_tag("level", "three")
	await get_tree().create_timer(2.0).timeout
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
	print("pending at the end ", cr.get_pending_reports().size())
	get_tree().quit()
