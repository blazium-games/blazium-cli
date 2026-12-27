extends Node2D

func ask(key: String) -> String:
	var out := []
	OS.execute("getprop", ["debug.t853." + key], out)
	return "".join(out).strip_edges()

func _ready() -> void:
	CrashReporter.freeze_report_ready.connect(func(id): print("T853 freeze_report_ready ", id))
	CrashReporter.upload_succeeded.connect(func(id, _code): print("T853 sent ", id))
	CrashReporter.upload_failed.connect(func(id, error, _code): print("T853 not sent ", id, " ", error))
	var consent := ask("consent")
	if consent != "":
		Analytics.set_consent({"crashes": consent != "no", "errors": false, "performance": consent == "perf", "usage": false})
	if "blazium.online" in str(ProjectSettings.get_setting("application/crash_reporter/endpoint")):
		CrashReporter.add_breadcrumb("TEST: crash of the public 0.9.155 on an Android emulator, tickets 853 and 1071. Not a real player.")
		CrashReporter.set_tag("purpose", "test")
	else:
		CrashReporter.add_breadcrumb("Opened the door for player@example.com")
	CrashReporter.set_tag("level", "2")
	var action := ask("do")
	print("T853 started consent=", consent, " allowed=", CrashReporter.is_crashes_allowed(), " do=", action, " freezes=", CrashReporter.get_freeze_reports().size())
	await get_tree().create_timer(5.0).timeout
	print("T853 now ", action)
	match action:
		"native":
			CrashReporter.induce_crash()
		"other":
			OS.crash("Second test crash")
		"perf_off":
			await get_tree().create_timer(4.0).timeout
			Analytics.set_consent({"crashes": true, "errors": false, "performance": false, "usage": false})
		"quit":
			get_tree().quit()
		"freeze_game":
			OS.delay_msec(90000)
		"freeze_ui":
			var runtime = Engine.get_singleton("AndroidRuntime")
			var java_thread = JavaClassWrapper.wrap("java.lang.Thread")
			runtime.getActivity().runOnUiThread(runtime.createRunnableFromGodotCallable(func(): java_thread.sleep(90000)))
		"send":
			for report in CrashReporter.get_freeze_reports():
				print("T853 upload ", CrashReporter.upload_report(report.id))
		"discard":
			for report in CrashReporter.get_freeze_reports():
				print("T853 discard ", CrashReporter.discard_report(report.id))
	await get_tree().create_timer(3.0).timeout
	print("T853 end")
