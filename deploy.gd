@tool
extends EditorPlugin

func _enter_tree():
    run_deploy.call_deferred()

func run_deploy():
    print("DEPLOY_PLUGIN_ACTIVE")
    for attempt in range(100):
        await get_tree().create_timer(1.0).timeout
        for control in get_tree().root.find_children("*", "MenuButton", true, false):
            if control.tooltip_text != "Remote Deploy":
                continue
            var popup: PopupMenu = control.get_popup()
            var android := false
            for index in popup.item_count:
                var text := popup.get_item_text(index)
                if popup.is_item_disabled(index):
                    android = text == "Android"
                    continue
                if not android or text.begins_with("Mirror") or popup.is_item_separator(index):
                    continue
                print("DEPLOY_SELECT ", text)
                popup.id_pressed.emit(popup.get_item_id(index))
                print("DEPLOY_RETURN")
                return
    print("DEPLOY_NOT_FOUND")
    get_tree().quit(3)
