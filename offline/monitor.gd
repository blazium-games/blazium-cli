extends Node

var control := WebSocketPeer.new()
var events := []
var pending := []
var origin := Time.get_ticks_msec()
@onready var client = GlobalLobbyClient

func mark(kind, value):
	events.append([Time.get_ticks_msec() - origin, kind, value])

func _ready():
	client.disconnected_from_server.connect(func(reason): mark("disconnected", reason))
	client.peer_left.connect(func(p, _kick): mark("left", p.id))
	client.peer_joined.connect(func(p): mark("joined", p.id))
	client.lobby_left.connect(func(_kick): mark("room_closed", true))
	client.peer_messaged.connect(func(p, msg): mark("chat", [p.id, msg]))
	client.connected_to_server.connect(func(p): mark("connected", p.id))
	control.connect_to_url("ws://127.0.0.1:8910")

func _process(_delta):
	control.poll()
	while control.get_available_packet_count():
		var command = JSON.parse_string(control.get_packet().get_string_from_utf8())
		execute(command)

func execute(command):
	var op = command[0]
	var arg = command[1]
	match op:
		"reset":
			events.clear()
			origin = Time.get_ticks_msec()
		"register":
			var result = await client.add_peer_user_data({"name": arg}).finished
			mark("register", result.error)
		"create":
			var result = await client.create_lobby("Demo", false, {}, int(arg), "").finished
			mark("create", result.error)
		"join":
			var result = await client.join_lobby("local", "").finished
			mark("join", result.error)
		"viewer":
			get_tree().change_scene_to_file("res://menus/lobby_viewer/lobby_viewer.tscn")
			await get_tree().scene_changed
		"send":
			send_chat(arg)
		"hello":
			hello(arg)
		"stop":
			client.disconnect_from_server()
		"shot":
			if not OS.has_feature("web"):
				await RenderingServer.frame_post_draw
				var image = get_viewport().get_texture().get_image()
				image.save_png(arg)
	var scene = get_tree().current_scene
	var state = {"events": events, "id": client.peer.id, "count": client.peers.size(), "room": client.lobby.get("id",""), "scene": scene.scene_file_path if scene else ""}
	if scene and scene.get("chat_text") != null:
		state["visible_chat"] = scene.chat_text.text
		state["visible_count"] = scene.lobby_label.text
		state["kick"] = []
		for row in scene.lobby_grid.get_children():
			if row.get_node("Button").visible:
				state["kick"].append(row.peer.id)
	if scene and scene.get("logs") != null:
		state["message"] = scene.logs.text
		state["name_prompt"] = scene.set_name_menu.visible
	control.send_text(JSON.stringify(state))

func send_chat(message):
	var result = await client.send_chat_message(message).finished
	mark("chat_result", [message, result.error])

func hello(name):
	var request = HTTPRequest.new()
	add_child(request)
	request.timeout = 8.0
	var err = request.request("http://127.0.0.1:8911/v1/demo/hello?name=" + name)
	if err == OK:
		var result = await request.request_completed
		mark("hello", [name, result[0], result[1], result[3].get_string_from_utf8()])
	else:
		mark("hello_error", err)
	request.queue_free()
