extends Node
func _ready() -> void:
	var crash := "crash" in OS.get_cmdline_user_args()
	Analytics.set_consent({"crashes": true, "errors": false, "performance": false, "usage": false})
	CrashReporter.upload_succeeded.connect(func(id, code): print("T994 sent ", id, " ", code))
	CrashReporter.upload_failed.connect(func(id, error, code): print("T994 not sent ", id, " ", error, " ", code))
	CrashReporter.set_tag("purpose", "test")
	CrashReporter.add_breadcrumb("TEST: crash of the public 0.9.155, ticket 994. Not a real player.")
	print("T994 start crash=", crash, " ", Engine.get_version_info().string)
	await get_tree().create_timer(3.0).timeout
	if crash:
		CrashReporter.induce_crash()
	await get_tree().create_timer(25.0).timeout
	get_tree().quit()
