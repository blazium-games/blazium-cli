extends Node

func _ready():
    process_mode = Node.PROCESS_MODE_ALWAYS
    call_deferred("check")

func check():
    var save := "user://upgrade_probe.dat"
    var previous := "none"
    if FileAccess.file_exists(save):
        previous = FileAccess.get_file_as_string(save)
    print("UPGRADE_SAVE=", previous)
    var file := FileAccess.open(save, FileAccess.WRITE)
    if file:
        file.store_string(OS.get_environment("PASS_ID"))
        file.close()
    var inputs := {}
    for action in InputMap.get_actions():
        if not str(action).begins_with("ui_"):
            inputs[action] = [InputMap.action_get_deadzone(action),str(InputMap.action_get_events(action))]
    print("UPGRADE_INPUT=", JSON.stringify(inputs))
    await get_tree().create_timer(1.5).timeout
    var scene = get_tree().current_scene
    if scene:
        print("UPGRADE_SCENE=", scene.scene_file_path)
    await RenderingServer.frame_post_draw
    var screen := get_viewport().get_texture().get_image()
    if screen and not screen.is_empty():
        screen.save_png(OS.get_environment("SHOT"))
    get_tree().quit()
