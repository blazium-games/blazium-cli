@tool
extends EditorPlugin
func _enter_tree() -> void:
	if "--import" in OS.get_cmdline_args():
		return
	await get_tree().create_timer(3.0).timeout
	var tools: Object = ClassDB.instantiate("JustAMCPToolExecutor")
	var start := Time.get_ticks_msec()
	var status: Dictionary = tools.call("execute_tool", "blazium_analytics_status", {})
	print("MCP status took ", Time.get_ticks_msec() - start, " ms")
	for preset: Dictionary in status.get("template_support", {}).get("presets", []):
		print("MCP preset ", preset.name, " ", preset.analytics_supported, " ", preset.warnings)
	print("MCP ask ", tools.call("execute_tool", "blazium_analytics_configure", {"performance_memory": true, "enabled": false}))
	tools.call("execute_tool", "blazium_analytics_configure", {"performance_memory": true, "script_errors": true, "performance_frame_window_sec": 30, "confirm": true})
	print("MCP set ", ProjectSettings.get_setting("application/analytics/performance/memory"), " ", ProjectSettings.get_setting("application/analytics/script_errors"), " ", ProjectSettings.get_setting("application/analytics/performance/frame_window_sec"))
	tools.free()
	get_tree().quit()
