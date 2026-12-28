extends AudioEffect
func _instantiate():
	return load("res://gd_effect_instance.gd").new()
