extends SceneTree
func _init() -> void:
	var games: Node = load("res://addons/blazium_games/blazium_games.gd").new()
	root.add_child(games)
	await process_frame
	games.set_consent(true)
	var analytics: Script = load("res://addons/blazium_games/blazium_analytics.gd")
	var ok: bool = games.is_consent_set() and FileAccess.file_exists("user://blazium_consent.cfg")
	print("RES ", Engine.get_version_info().string, " ", analytics.get_script_constant_map().get("SDK_VERSION"), " consent saved: ", ok)
	quit(0 if ok else 1)
