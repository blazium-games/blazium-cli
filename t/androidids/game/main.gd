extends Node2D
# T_CASE (on Android the property debug.t155.case) is "answer,seconds,end":
#   answer: accept or decline (a click in the engine's window), code (an answer of the game itself), keep,
#     ask (no answer, the game itself sends what waits), unset (takes the answer back, then the same), late (takes it back after 4 seconds)
#   end: crash, quit, memory (takes memory until the system ends the game)

func ask() -> PackedStringArray:
	var text := OS.get_environment("T_CASE")
	if OS.get_name() == "Android":
		var out := []
		OS.execute("getprop", ["debug.t155.case"], out)
		text = "".join(out).strip_edges()
	return text.split(",")

func say(text: String) -> void:
	print("T155 ", text)

func _ready() -> void:
	# Nothing may reach the real service.
	var address := IP.resolve_hostname("api.blazium.online")
	if not address in ["127.0.0.1", "10.0.2.2", "::1", "0:0:0:0:0:0:0:1"]:
		say("STOP the address is " + address)
		OS.kill(OS.get_process_id())
		return
	var todo := ask()
	if not (Engine.has_singleton("Analytics") and Engine.has_singleton("CrashReporter")):
		say("STOP a part of the engine is missing")
		OS.kill(OS.get_process_id())
		return
	var a: Object = Engine.get_singleton("Analytics")
	CrashReporter.upload_succeeded.connect(func(id, code): say("sent %s %s" % [id, code]))
	CrashReporter.upload_failed.connect(func(id, text, code): say("not sent %s %s %s" % [id, text, code]))
	say("started %s renderer %s waiting %d" % [todo, RenderingServer.get_video_adapter_name(), CrashReporter.get_pending_reports().size()])
	if todo[0] == "code":
		a.set_telemetry_consent({"crashes": true, "errors": true, "performance": true, "usage": true})
	elif todo[0] == "nousage":
		a.set_category_consent("usage", false)
	elif todo[0] in ["accept", "decline"]:
		var window: Control = ClassDB.instantiate("TelemetryConsentDialog")
		window.hide()
		add_child(window)
		window.open_dialog()
		for i in 10:
			await get_tree().process_frame
		var button: Button = window.find_child("AcceptAllButton" if todo[0] == "accept" else "DeclineAllButton", true, false)
		var at := button.get_global_rect().get_center()
		for down in [true, false]:
			var click := InputEventMouseButton.new()
			click.button_index = MOUSE_BUTTON_LEFT
			click.pressed = down
			click.position = at
			click.global_position = at
			Input.parse_input_event(click)
			for i in 3:
				await get_tree().process_frame
		say("window closed %s inside the screen %s" % [not window.is_visible_in_tree(), get_viewport_rect().has_point(at)])
	elif todo[0] == "unset":
		a.set_telemetry_consent({"crashes": "unset"})
	elif todo[0] == "late":
		get_tree().create_timer(4.0).timeout.connect(func(): say("taken back %d" % a.set_telemetry_consent({"crashes": "unset"})))
	if todo[0] in ["ask", "unset"]:
		for report in CrashReporter.get_pending_reports():
			say("own call %s %d" % [report.id, CrashReporter.upload_report(report.id)])
	say("answers %s" % a.get_telemetry_consent())
	a.track("mark", {"case": todo[0]})
	CrashReporter.set_tag("player", "tess.miller@example.com")
	CrashReporter.set_tag("password", "hunter2")
	CrashReporter.set_tag("level", "dock")
	CrashReporter.add_breadcrumb("Saved to /home/tessmiller/save.dat for 203.0.113.77 token=tess4242abcd4242abcd")
	CrashReporter.add_breadcrumb("Saved to C:\\Users\\tessmiller\\save.dat")
	CrashReporter.add_breadcrumb("Opened the map")
	print("mail tess.miller@example.com ip 203.0.113.77 file /home/tessmiller/save.dat or C:\\Users\\tessmiller\\save.dat token=tess4242abcd4242abcd password=hunter2 end of the text line")
	print("own folder ", OS.get_user_data_dir(), " end of the folder line")
	print("own names ", OS.get_environment("USERNAME" if OS.get_name() == "Windows" else "USER"), " on ", OS.get_environment("COMPUTERNAME" if OS.get_name() == "Windows" else "HOSTNAME"), " end of the name line")
	print("started with --password hunter2 end of the option line")
	await get_tree().create_timer(float(todo[1])).timeout
	say("now " + todo[2])
	if todo[2] == "memory":
		var random := Crypto.new()
		var kept: Array[PackedByteArray] = []
		while true: # Random bytes, because the system packs memory that is easy to pack.
			kept.append(random.generate_random_bytes(8 << 20))
			if kept.size() % 16 == 0:
				say("took %d MB" % (kept.size() * 8))
			await get_tree().process_frame
	if todo[2] == "crash":
		CrashReporter.induce_crash()
	get_tree().quit()
