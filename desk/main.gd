extends Node
func _ready() -> void:
	var crash := "crash" in OS.get_cmdline_user_args()
	Analytics.set_consent({"crashes": true, "errors": false, "performance": false, "usage": false})
	CrashReporter.upload_succeeded.connect(func(id, code): print("FRAME_TEST sent ", id, " ", code))
	CrashReporter.upload_failed.connect(func(id, error, code): print("FRAME_TEST not sent ", id, " ", error, " ", code))
	CrashReporter.set_tag("purpose", "test")
	CrashReporter.set_tag("run", "linux-release-198")
	CrashReporter.add_breadcrumb("TEST linux-release-198. Synthetic Linux test, not a real player.")
	print("FRAME_TEST start crash=", crash, " ", Engine.get_version_info().string)
	await get_tree().create_timer(3.0).timeout
	if crash and CrashReporter.get_endpoint() == "http://127.0.0.1:18653/api/v1/public/crashes":
		CrashReporter.induce_crash()
	await get_tree().create_timer(25.0).timeout
	get_tree().quit()
