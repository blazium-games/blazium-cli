extends Node


func _ready() -> void:
	print("START")
	var node := Node.new()
	node.set_script(load("res://case.luau"))
	add_child(node)
	node.call("run")
	print("ALIVE")
	get_tree().quit()
