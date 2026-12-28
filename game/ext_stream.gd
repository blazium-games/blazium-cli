extends AudioStream
func _instantiate_playback():
	return ClassDB.instantiate("ExtPlayback")
