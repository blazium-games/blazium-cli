@tool
extends EditorPlugin
var _export := TvExport.new()
func _enter_tree() -> void:
	add_export_plugin(_export)
func _exit_tree() -> void:
	remove_export_plugin(_export)

class TvExport extends EditorExportPlugin:
	func _get_name() -> String:
		return "TvFeatures"
	func _supports_platform(platform: EditorExportPlatform) -> bool:
		return platform is EditorExportPlatformAndroid
	func _get_android_manifest_element_contents(_platform: EditorExportPlatform, _debug: bool) -> String:
		var path := OS.get_environment("TV_XML")
		var text := FileAccess.get_file_as_string(path) if path else ""
		print("TVF plugin adds ", text.count("<uses-feature"), " features")
		return text
