extends SceneTree

var phase: String
var display := Label.new()
var failed := false

func _initialize() -> void:
    call_deferred("exercise")

func observe(row: String) -> void:
    print(row)
    display.text += "\n" + row

func verify(condition: bool, row: String) -> void:
    if not condition:
        failed = true
    observe(("OK    " if condition else "FAIL  ") + row)

func exercise() -> void:
    phase = OS.get_cmdline_user_args()[0]
    root.size = Vector2i(950, 520)
    RenderingServer.set_default_clear_color(Color("#182331"))
    root.add_child(display)
    display.position = Vector2(30, 26)
    display.add_theme_font_size_override("font_size", 21)
    display.text = "Native SDK 2.4.16    /    Synthetic game    /    " + phase
    verify(not Engine.is_editor_hint(), "Game process")
    verify(BlaziumGames.is_library_loaded(), "Native library loaded")
    if OS.get_environment("EXPECTED_MODE") == "fixed":
        verify(BlaziumGames.probe_symbols().get("BlaziumAPI_HoldSavedBugReports") == "present", "The library supports holding waiting reports")
    var expected_hold := phase in ["school", "child", "delete-running", "old-school"]
    verify(Analytics.is_restricted_session() == expected_hold, "Restricted before init = " + str(expected_hold))
    if phase == "delete-before":
        Analytics.delete_my_data()
        observe("Requested local deletion before init")
    var started := BlaziumGames.init()
    verify(started == "OK", "Standalone init returned " + started)
    if failed:
        quit(2)
        return
    var before := BlaziumGames.saved_bug_report_count()
    observe("Waiting at startup    " + str(before))
    if phase == "switch":
        Analytics.set_restricted_session(true)
        verify(Analytics.is_restricted_session(), "Restricted before the first callback")
    if phase.begins_with("seed"):
        await create_timer(0.45).timeout
        verify(before == 0, "Started empty")
        var reply := BlaziumGames.report_bug("Synthetic offline menu feedback " + phase, "0.1", "Linux", "x86_64", "", "1abe16e2-2946-43c5-bab1-bd84b568414d")
        observe("Native result   " + str(reply.get("code", "")) + "   " + str(reply.get("not_saved_code", "")))
        verify(bool(reply.get("saved", false)) and not reply.get("pending", false), "Stored locally by the SDK")
        verify(BlaziumGames.saved_bug_report_count() == 1, "One report waiting")
    elif phase == "old-school":
        await create_timer(2.0).timeout
        verify(BlaziumGames.saved_bug_report_count() == 0, "Earlier release sent the report during a restricted session")
    elif phase in ["school", "child", "delete-running", "switch"]:
        verify(before == 1, "One report carried over")
        await create_timer(1.8).timeout
        verify(BlaziumGames.saved_bug_report_count() == 1, "Still waiting during the restricted session")
        if phase == "switch":
            Analytics.set_restricted_session(false)
            var marker := FileAccess.open(OS.get_environment("RELEASE_MARKER"), FileAccess.WRITE)
            marker.store_string("ready")
            marker.close()
            verify(not Analytics.is_restricted_session(), "Normal session resumed")
            await create_timer(2.0).timeout
            verify(BlaziumGames.saved_bug_report_count() == 0, "Retry completed")
        elif phase == "delete-running":
            Analytics.delete_my_data()
            verify(BlaziumGames.saved_bug_report_count() == 0, "Local deletion cleared the native queue")
    elif phase in ["restart", "delete-before", "empty"]:
        await create_timer(1.8).timeout
        verify(BlaziumGames.saved_bug_report_count() == 0, "Queue empty after startup")
    else:
        verify(false, "Unknown phase")
    observe("Waiting before shutdown    " + str(BlaziumGames.saved_bug_report_count()))
    await RenderingServer.frame_post_draw
    var img := root.get_texture().get_image()
    var saved := img.save_png(OS.get_environment("EVIDENCE") + "/" + phase + ".png")
    BlaziumGames.shutdown()
    if failed or saved != OK:
        quit(3)
        return
    print("PASS " + phase)
    quit(0)
