extends Node2D
# Static picture, so that screenshots before and after a change can be compared.
var n := 0
var taps := 0
func _ready() -> void:
	get_window().size_changed.connect(state.bind("resized"))
	print("T348 start ", Engine.get_version_info().string)
func state(what: String) -> void:
	print("T348 ", what, " window ", get_window().size, " view ", get_viewport_rect().size, " scale ", get_window().content_scale_factor, " font ", ThemeDB.fallback_font_size, " screen scale ", DisplayServer.screen_get_scale(), " taps ", taps)
func _process(_d: float) -> void:
	n += 1
	$Label.text = "Drawing test\ntaps %d" % taps
	if n % 60 == 0:
		state("frame %d" % n)
func _draw() -> void:
	draw_rect(Rect2(100, 300, 400, 200), Color.RED)
	draw_circle(Vector2(300, 700), 100, Color.ORANGE)
	draw_string(ThemeDB.fallback_font, Vector2(100, 950), "Text 48", HORIZONTAL_ALIGNMENT_LEFT, -1, 48)
func _input(e: InputEvent) -> void:
	if e is InputEventScreenTouch and e.pressed:
		taps += 1
		print("T348 tap ", e.position)
