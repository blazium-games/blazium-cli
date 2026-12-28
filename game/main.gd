extends Node

func _ready():
	var mode := OS.get_environment("MODE")
	var state := OS.get_environment("STATE")
	var player := AudioStreamPlayer.new()
	add_child(player)
	match mode:
		"plain", "gd_attached", "gd_effect", "cs_effect":
			var generator := AudioStreamGenerator.new()
			player.stream = generator
		"gd":
			player.stream = load("res://gd_stream.gd").new()
		"cs":
			player.stream = load("res://CsStream.cs").new()
		"ext":
			player.stream = load("res://ext_stream.gd").new()
	if mode == "gd_effect":
		AudioServer.add_bus_effect(0, load("res://gd_effect.gd").new())
	if mode == "cs_effect":
		AudioServer.add_bus_effect(0, load("res://CsEffect.cs").new())
	player.play()
	if mode == "gd_attached":
		player.get_stream_playback().set_script(load("res://gd_attached.gd"))
	await get_tree().create_timer(0.3).timeout
	print("STARTED ", mode, " ", state, " playing ", player.playing)
	if state == "stop":
		player.stop()
	if state == "pause":
		player.stream_paused = true
	get_tree().quit()
