@tool
extends EditorPlugin

# Trusted synthetic test project only. Never present this bridge to imported projects.
signal revision_applied(revision: int, x: int)

const SCENE := "res://main.tscn"
const TOOL := "scene_get_current"
const EXECUTOR := "JustAMCPToolExecutor"
const API_NAME := "__SharedSceneFixture"
const MAX_REVISION := 2147483647
var _host: Object
var _executor: Object
var _marker: Node2D
var _revision := 0
var _expected := Vector2(64, 112)
var _opened := false
var _live := false
var _frames := 0


func _enter_tree() -> void:
    set_process(false)
    if not Engine.is_editor_hint() or not OS.has_feature("web"):
        return
    var bridge := Engine.get_singleton("JavaScriptBridge")
    if bridge == null:
        return
    _host = bridge.call("get_interface", API_NAME)
    if _host == null:
        return
    scene_changed.connect(_scene_changed)
    revision_applied.connect(_on_revision)
    _emit("plugin_entered")
    set_process(true)


func _exit_tree() -> void:
    set_process(false)
    if is_instance_valid(_executor):
        _executor.free()
        _executor = null
    if _host != null:
        _emit("plugin_exited")
        _host = null


func _emit(event: String, body: Dictionary = {}) -> void:
    _host.publish(JSON.stringify({"event": event, "data": body}))


func _scene_changed(root: Node) -> void:
    if root != null and root.scene_file_path == SCENE:
        _emit("scene_changed", {"scene": SCENE})


func _on_revision(number: int, value: int) -> void:
    _emit("revision_applied", {"revision": number, "x": value})


func _fail(code: String) -> void:
    set_process(false)
    _emit("failed", {"error": code})


func _schema_enabled() -> bool:
    if not ClassDB.can_instantiate(EXECUTOR) or not ClassDB.class_has_method(EXECUTOR, "execute_tool"):
        return false
    if not ClassDB.class_has_method(EXECUTOR, "get_tool_schemas"):
        return false
    _executor = ClassDB.instantiate(EXECUTOR)
    if _executor == null:
        return false
    # Keep normal settings and exclude disabled tools. Discovery pagination is irrelevant.
    var schemas: Array = ClassDB.class_call_static(EXECUTOR, "get_tool_schemas", false, false, false, false)
    for schema: Dictionary in schemas:
        if schema.get("name", "") == "blazium_" + TOOL:
            var args: Dictionary = schema.get("inputSchema", {})
            return args.get("type") == "object" and args.get("required", []).is_empty() and schema.get("_meta", {}).get("enabled", true)
    return false


func _setup_scene() -> void:
    _frames += 1
    var root := EditorInterface.get_edited_scene_root()
    if root == null:
        if not _opened and _frames > 60 and not EditorInterface.get_resource_filesystem().is_scanning():
            _opened = true
            EditorInterface.open_scene_from_path(SCENE)
        return
    # Wait until the editor has restored its layout before selecting the canvas.
    if _frames < 12 or EditorInterface.get_resource_filesystem().is_scanning():
        return
    if root.scene_file_path != SCENE or root.name != &"SharedScene":
        _fail("wrong_scene")
        return
    _marker = root.get_node_or_null("Marker") as Node2D
    if _marker == null or _marker.position != _expected:
        _fail("wrong_marker")
        return
    if not _schema_enabled():
        _fail("schema_unavailable")
        return
    _emit("schema_verified", {"name": "blazium_" + TOOL})
    EditorInterface.set_main_screen_editor("2D")
    var selection := EditorInterface.get_selection()
    selection.clear()
    selection.add_node(_marker)
    var state := _inspect()
    if not state.get("ok", false):
        _fail(state.error)
        return
    _live = true
    _emit("ready", state)


func _inspect() -> Dictionary:
    var root := EditorInterface.get_edited_scene_root()
    if root == null or root.scene_file_path != SCENE or not is_instance_valid(_marker) or root.get_node_or_null("Marker") != _marker:
        return {"ok": false, "error": "scene_changed"}
    # This is the only native tool call. The request cannot select a tool or arguments.
    var result: Dictionary = _executor.call("execute_tool", TOOL, {})
    if result.get("ok") != true:
        return {"ok": false, "error": "executor_refused"}
    if result.get("path") != SCENE or str(result.get("root_name")) != "SharedScene" or result.get("root_type") != "Node2D":
        return {"ok": false, "error": "tool_scene_mismatch"}
    if _marker.position != _expected:
        return {"ok": false, "error": "local_conflict"}
    return {"ok": true, "tool": TOOL, "scene": result.path, "root_name": str(result.root_name),
        "root_type": result.root_type, "revision": _revision, "x": int(_marker.position.x)}


func _integer(value: Variant, maximum: int) -> bool:
    if typeof(value) != TYPE_INT and typeof(value) != TYPE_FLOAT:
        return false
    return is_finite(float(value)) and value >= 0 and value <= maximum and value == int(value)


func _request(command: Dictionary) -> Dictionary:
    if command.size() == 1 and command.get("kind") == "inspect":
        return _inspect()
    if command.size() != 3 or command.get("kind") != "apply" or not _integer(command.get("revision"), MAX_REVISION) or not _integer(command.get("x"), 640):
        return {"ok": false, "error": "invalid_operation"}
    var number := int(command.revision)
    var value := int(command.x)
    var current := _inspect()
    if current.get("ok") != true:
        return current
    if number > 0 and number == _revision and value == int(_expected.x):
        return current
    if number != _revision + 1:
        return {"ok": false, "error": "revision_conflict", "revision": _revision}
    var next := Vector2(value, _expected.y)
    if next != _expected:
        var history := get_undo_redo()
        history.create_action("Move shared marker", UndoRedo.MERGE_DISABLE, _marker)
        history.add_do_property(_marker, &"position", next)
        history.add_undo_property(_marker, &"position", _expected)
        history.commit_action()
    if _marker.position != next:
        return {"ok": false, "error": "edit_failed"}
    _expected = next
    _revision = number
    revision_applied.emit(number, value)
    return _inspect()


func _process(_delta: float) -> void:
    if not _live:
        _setup_scene()
        return
    # Poll on the editor thread. Avoid re-entering the threaded engine from JS.
    var wire: String = _host.take()
    if wire.is_empty():
        return
    var parsed: Variant = JSON.parse_string(wire)
    if parsed is Dictionary:
        _emit("reply", _request(parsed))
    else:
        _emit("reply", {"ok": false, "error": "invalid_operation"})
