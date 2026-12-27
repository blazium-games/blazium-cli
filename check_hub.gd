extends Control

const Starters = preload("res://scripts/gdscript/hub_starters.gd")

func _ready() -> void:
	get_tree().create_timer(280.0).timeout.connect(func(): get_tree().quit(20))
	print("HUB_START")
	check_projects.call_deferred()

func check_projects() -> void:
	HubCli.set_cli_path(OS.get_environment("CHECK_CLI"))
	var target := OS.get_environment("CHECK_PROJECTS")
	var output := OS.get_environment("CHECK_EVIDENCE")
	var entries := Starters.parse_catalog(JSON.parse_string(FileAccess.get_file_as_string(OS.get_environment("CHECK_CATALOG"))))
	for starter in ["template_3d_empty", "template_2d_empty", "template_android"]:
		var selected := {}
		for entry in entries:
			if entry.get("name") == starter:
				selected = entry
		if selected.is_empty():
			push_error("Catalog does not contain " + starter)
			get_tree().quit(2)
			return
		print("HUB_PAGE ", starter)
		var page = load("res://scenes/views/templates.tscn").instantiate()
		add_child(page)
		page.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
		await get_tree().process_frame
		page.open_detail(selected)
		var project := "Trial_" + str(starter)
		page.project_name_edit.text = project
		page.parent_dir_edit.text = target
		print("HUB_REQUEST ", project)
		await page._on_create()
		print("HUB_COMPLETED ", page._created_path)
		await get_tree().create_timer(0.5).timeout
		RenderingServer.force_draw()
		get_viewport().get_texture().get_image().save_png(output.path_join(str(starter) + ".png"))
		if page._created_path != target.path_join(project) or not page.done_panel.visible:
			push_error("Creation failed for %s %s" % [starter, page.problem_label.text])
			get_tree().quit(3)
			return
		print("HUB_CREATED ", project)
		page.queue_free()
		await get_tree().process_frame
	get_tree().quit(0)
