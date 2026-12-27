extends Node
var n := 0
func _process(_d: float) -> void:
	n += 1
	if n == 60:
		print("TVCHECK frame 60")
