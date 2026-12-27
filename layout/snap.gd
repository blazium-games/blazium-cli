extends Node

func _ready():
	process_mode = Node.PROCESS_MODE_ALWAYS
	call_deferred("capture")

func capture():
	await get_tree().create_timer(2.0).timeout
	await RenderingServer.frame_post_draw
	var size := get_viewport().get_visible_rect().size
	var visible := []
	for label in get_tree().current_scene.find_children("*","Label",true,false):
		if label.is_visible_in_tree() and label.text != "":
			var rect: Rect2 = label.get_global_transform_with_canvas() * Rect2(Vector2.ZERO, label.size)
			visible.append([label.name, label.text, rect.position, rect.end])
	print("LAYOUT_RESULT ",JSON.stringify([size, get_window().size, get_tree().current_scene.scene_file_path, visible]))
	get_viewport().get_texture().get_image().save_png(OS.get_environment("SHOT"))
	get_tree().quit()
