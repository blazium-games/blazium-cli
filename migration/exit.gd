extends Node
func _ready():
    process_mode = PROCESS_MODE_ALWAYS
    await get_tree().create_timer(3.0).timeout
    await RenderingServer.frame_post_draw
    var image = get_viewport().get_texture().get_image()
    image.save_png(OS.get_environment("SHOT"))
    var kind = OS.get_environment("EXIT_KIND")
    var controls = get_tree().root.find_children("*", "Button", true, false)
    var audio = get_tree().root.find_children("*", "AudioStreamPlayer", true, false)
    print("EXIT_KIND ", kind, " audio ", audio.size())
    if kind == "menu":
        for button in controls:
            if button.is_visible_in_tree() and not button.disabled and button.text.to_lower().strip_edges() in ["quit", "exit", "quit game", "exit game"]:
                print("EXIT_KIND button ", button.get_path())
                button.pressed.emit()
                await get_tree().create_timer(2.0).timeout
                break
        print("EXIT_KIND window close fallback")
        get_tree().root.propagate_notification(NOTIFICATION_WM_CLOSE_REQUEST)
        await get_tree().process_frame
    if kind == "stop":
        for player in audio:
            player.stop()
            player.stream = null
        await get_tree().create_timer(0.5).timeout
    get_tree().quit()
