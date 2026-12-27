extends Node

signal ping
var waiter: Node
var frames := 0

func _ready() -> void:
	waiter = Node.new()
	waiter.set_script(load("res://waiter.luau"))
	add_child(waiter)
	print("RESULT direct ", waiter.call("run", ping) == null)
	speed()

func speed() -> void:
	var idle: Script = load("res://idle.luau")
	var nodes: Array[Node] = []
	for i in 1000:
		var node := Node.new()
		node.set_script(idle)
		nodes.push_back(node)
	for run in 7:
		var start := Time.get_ticks_usec()
		for frame in 200:
			for node in nodes:
				node.call("_process", 0.016)
		print("SPEED process ", (Time.get_ticks_usec() - start) / 200000.0, " us a call")
	for node in nodes:
		node.free()

func _process(_delta: float) -> void:
	frames += 1
	OS.delay_msec(10)
	if frames % 10 == 0:
		ping.emit()
	if waiter.call("is_done") or frames > 1000:
		print("RESULT done ", waiter.call("is_done"))
		get_tree().quit()
