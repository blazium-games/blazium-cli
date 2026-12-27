extends Node

func _ready() -> void:
    get_tree().auto_accept_quit = false
    var rect := ColorRect.new()
    rect.color = Color("#21476b")
    rect.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
    add_child(rect)
    var label := Label.new()
    label.text = "SDK 36    /    Android export"
    label.add_theme_font_size_override("font_size", 42)
    label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
    label.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
    label.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT)
    rect.add_child(label)
    for pos in [Vector2.ZERO, Vector2(0.98,0), Vector2(0,0.96), Vector2(0.98,0.96)]:
        var marker := ColorRect.new()
        marker.color = Color("#55f7c5")
        marker.anchor_left = pos.x
        marker.anchor_top = pos.y
        marker.anchor_right = pos.x + 0.02
        marker.anchor_bottom = pos.y + 0.04
        rect.add_child(marker)
    await get_tree().create_timer(1.0).timeout
    print("UPGRADE_READY ", DisplayServer.get_display_safe_area(), " ", get_viewport().get_visible_rect())

func _notification(what: int) -> void:
    if what == NOTIFICATION_WM_GO_BACK_REQUEST:
        print("UPGRADE_BACK")
