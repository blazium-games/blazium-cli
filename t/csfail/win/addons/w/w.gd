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
	list.select(0); list.item_selected.emit(0)
	for f: Node in all(d, "EditorFileDialog", []) + all(d, "FileDialog", []):
		for c in f.get_signal_connection_list("file_selected"):
			if str(c.callable).contains("pck_zip_selected"):
				print("WINDOW dialog ", f); f.file_selected.emit("/tmp/window.pck")
	await get_tree().create_timer(2).timeout
	for a: AcceptDialog in all(d, "AcceptDialog", []):
		if a.title == "Project Export":
			print("WINDOW RESULT visible=", a.visible, " text=", all(a, "RichTextLabel", [])[0].get_parsed_text().replace("\n", " / "))
	get_tree().quit()
