extends Node3D

const CODE := "shader_type spatial; void fragment() { ALBEDO = vec3(UV, step(0.5, fract(UV.x * 6.0))); ROUGHNESS = 0.4; }"

func _ready() -> void:
	var camera := Camera3D.new()
	add_child(camera)
	camera.look_at_from_position(Vector3(3, 3, 4), Vector3.ZERO)
	var sun := DirectionalLight3D.new()
	sun.shadow_enabled = true
	sun.rotation_degrees = Vector3(-50, 40, 0)
	add_child(sun)
	var paint := ShaderMaterial.new()
	paint.shader = Shader.new()
	paint.shader.code = CODE
	for shape: Array in [[SphereMesh.new(), Vector3(0, 1, 0), paint], [PlaneMesh.new(), Vector3.ZERO, StandardMaterial3D.new()]]:
		var body := MeshInstance3D.new()
		body.mesh = shape[0]
		body.position = shape[1]
		body.material_override = shape[2]
		body.scale = Vector3.ONE * (3.0 if shape[0] is PlaneMesh else 1.0)
		add_child(body)
	var text := Label.new()
	text.text = "Compatibility with ANGLE"
	text.position = Vector2(20, 20)
	add_child(text)
	for i in 30:
		await get_tree().process_frame
	await RenderingServer.frame_post_draw
	var folder := OS.get_executable_path().get_base_dir()
	get_viewport().get_texture().get_image().save_png(folder.path_join("shot.png"))
	var file := FileAccess.open(folder.path_join("result.txt"), FileAccess.WRITE)
	file.store_line(Engine.get_architecture_name())
	file.store_line(RenderingServer.get_video_adapter_name())
	file.store_line(RenderingServer.get_video_adapter_api_version())
	file.close()
	get_tree().quit()
