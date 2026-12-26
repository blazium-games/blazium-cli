extends Node2D
var n := 0
var taps := 0
func _ready() -> void:
	print("T348 start ", Engine.get_version_info().string, " ", OS.get_name(), " ", Engine.get_architecture_name(), " ", RenderingServer.get_video_adapter_name())
	var f := FileAccess.open("user://save.txt", FileAccess.WRITE)
	f.store_string("saved")
	f.close()
	print("T348 save ", FileAccess.get_file_as_string("user://save.txt"))
	var t := Thread.new()
	t.start(func(): return range(1000).reduce(func(a, b): return a + b))
	print("T348 thread ", t.wait_to_finish())
func _process(_d: float) -> void:
	n += 1
	$Label.text = "Page size test\nframe %d, taps %d" % [n, taps]
	queue_redraw()
	if n % 120 == 0:
		print("T348 frame ", n)
func _draw() -> void:
	draw_circle(Vector2(640 + 300 * sin(n * 0.05), 480), 60, Color.ORANGE)
func _input(e: InputEvent) -> void:
	if e is InputEventScreenTouch and e.pressed:
		taps += 1
		print("T348 tap ", e.position)
	if e is InputEventKey and e.pressed:
		print("T348 key ", e.as_text())
