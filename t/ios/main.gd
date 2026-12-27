extends Node3D
var n := 0
var box := MeshInstance3D.new()

func _ready() -> void:
	box.mesh = BoxMesh.new()
	var m := StandardMaterial3D.new()
	m.albedo_color = Color.ORANGE
	box.material_override = m
	add_child(box)
	var c := Camera3D.new()
	c.position = Vector3(0, 0, 4)
	add_child(c)
	var l := DirectionalLight3D.new()
	l.rotation = Vector3(-0.7, 0.5, 0)
	add_child(l)
	var t := Label.new()
	t.text = "Started in the simulator\n%s, %s" % [Engine.get_architecture_name(), OS.get_model_name()]
	t.position = Vector2(80, 120)
	t.add_theme_font_size_override("font_size", 40)
	add_child(t)
	print("T1038 start ", Engine.get_architecture_name(), " ", OS.get_model_name(), " ", RenderingServer.get_video_adapter_name(), " debug ", OS.is_debug_build())

func _process(d: float) -> void:
	n += 1
	box.rotate_y(d)
	if n == 60:
		print("T1038 frame 60")
