extends AudioStream
func _instantiate_playback():
	return load("res://gd_playback.gd").new()
