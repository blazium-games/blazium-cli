extends Node
## Sends bug reports to a stand-in for the page. No report leaves the computer.
var done: Dictionary = {}

func _ready() -> void:
	BlaziumGames.bug_report_finished.connect(func(result: Dictionary) -> void: done = result)
	print("GAME init ", BlaziumGames.init())
	await report("lost", "The door is stuck") # The page loses the answer to this one.
	await report("again", "The door is stuck")
	await report("new", "The door is stuck")
	await report("other", "The lamp is dark")
	BlaziumGames.set_consent("{\"usage\":true}")
	BlaziumGames.record_event("door")
	await get_tree().create_timer(1.0).timeout
	await report("yes", "After a yes")
	BlaziumGames.set_consent("{\"usage\":false}")
	await get_tree().create_timer(1.0).timeout
	await report("no", "After a no")
	print("GAME end")

func report(what: String, text: String) -> void:
	done = {}
	var now: Dictionary = BlaziumGames.report_bug(text, "1.0", "Web", "wasm32", "a log line", "build-1")
	print("GAME returned ", what, " ", JSON.stringify(now))
	if what == "again":
		print("GAME busy ", JSON.stringify(BlaziumGames.report_bug("Too early", "1.0", "Web", "wasm32", "", "build-1")))
	for i in 100:
		if not done.is_empty():
			break
		await get_tree().create_timer(0.1).timeout
	print("GAME finished ", what, " ", JSON.stringify(done))
