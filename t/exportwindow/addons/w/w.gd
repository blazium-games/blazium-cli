@tool
extends EditorPlugin

func _enter_tree() -> void:
	if DisplayServer.get_name() != "headless":
		run.call_deferred()

func all(n: Node, c: String, r: Array) -> Array:
	if n.is_class(c):
		r.append(n)
	for k in n.get_children(true):
		all(k, c, r)
	return r

func run() -> void:
	await get_tree().create_timer(15).timeout
	var root := get_tree().root
	for m: PopupMenu in all(root, "PopupMenu", []):
		for i in m.item_count:
			if m.get_item_text(i).begins_with("Export...") or m.get_item_text(i) == "Export…":
				print("WINDOW menu ", m.get_item_text(i)); m.id_pressed.emit(m.get_item_id(i))
	await get_tree().create_timer(3).timeout
	var d: Node = all(root, "ProjectExportDialog", [])[0]
	var list: ItemList = all(d, "ItemList", [])[0]
	print("WINDOW visible ", d.visible, " presets ", list.item_count)
	for i in list.item_count:
		list.select(i); list.item_selected.emit(i)
		await get_tree().create_timer(12 if i == 0 else 8).timeout # A template for iOS or macOS is large.
		var text := ""
		for l: Node in all(d, "Label", []) + all(d, "RichTextLabel", []):
			if l.is_visible_in_tree():
				text += " / " + (l.get_parsed_text() if l is RichTextLabel else l.text)
		# The hint beside the option of our plugin. The window asks the preset for it in the same way.
		for e: Node in all(d, "EditorInspector", []):
			if e.get_edited_object() is EditorExportPreset:
				text += " / OPTION " + str(e.get_edited_object().call("_get_property_warning", "blazium/export_build_manifest"))
		print("WINDOW PRESET ", list.get_item_text(i).get_slice(" (", 0), " ", text.replace("\n", " / "))
	print("WINDOW end")
	get_tree().quit()
