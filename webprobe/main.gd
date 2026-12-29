extends Label

var replies: Array = []
var events: Array = []
var failed := false

func verify(condition: bool, what: String) -> void:
    if failed:
        return
    if not condition:
        failed = true
    text += ("FAIL  " if failed else "PASS  ") + what + "\n"
    print("LOBBY_TEST ", what, " ", condition)

func answer(method: String, result: Dictionary) -> void:
    replies.append([method, result])

func packet(event: String, data: Dictionary) -> void:
    events.append([event, data])

func wait_reply(method: String) -> Dictionary:
    for frame in range(300):
        if replies.size() > 0:
            var pair: Array = replies.pop_front()
            if pair[0] == method:
                return pair[1]
            verify(false, "Unexpected method " + str(pair[0]))
            return {}
        await get_tree().process_frame
    verify(false, "Timeout " + method)
    return {}

func _ready() -> void:
    text = "Browser export   /   simulated page host\n\n"
    var games = Engine.get_singleton("BlaziumGames")
    verify(games != null, "Engine singleton available")
    if failed:
        return
    JavaScriptBridge.eval("window.installLobbyProbe()")
    games.web_call_finished.connect(answer)
    games.web_lobby_event.connect(packet)
    verify(games.create_lobby("").get("code") == "NOT_SUPPORTED", "Older SDK refused")
    JavaScriptBridge.eval("window.Blazium.version='1.7.1'")
    verify(games.create_lobby("").get("pending", false), "Creation waits for the page")
    var created := await wait_reply("lobby.create")
    verify(created.get("data", {}).get("lobby_id") == "probe", "Received lobby ID")
    await get_tree().process_frame
    verify(events.size() == 1 and events[0][1].get("op") == "seated", "Seat event reached the game")
    events.clear()
    JavaScriptBridge.eval("window.inject('lobby.message',{op:'stale'})")
    games.leave_lobby()
    await wait_reply("lobby.forget")
    verify(events.is_empty(), "Leave discarded queued messages")
    verify(games.join_lobby("probe").get("pending", false), "Join waits for the page")
    var joined := await wait_reply("lobby.join")
    verify(joined.get("data", {}).get("lobby_id") == "probe", "Rejoined the same lobby")
    await get_tree().process_frame
    verify(events.size() == 1 and events[0][1].get("op") == "seated", "Only the current listener received the seat")
    events.clear()
    games.send_chat("Hello")
    var sent := await wait_reply("lobby.chat")
    await get_tree().process_frame
    verify(sent.get("ok", false) and events.size() == 1 and events[0][1].get("payload", {}).get("message") == "Hello", "Chat round trip")
    events.clear()
    JavaScriptBridge.eval("window.inject('lobby.message',{op:'old'});window.inject('auth.changed',{});window.inject('lobby.credentials_invalidated',{})")
    for frame in range(5):
        await get_tree().process_frame
    verify(events.size() == 1 and events[0][0] == "lobby.credentials_invalidated", "Player change cleared old events exactly once")
    print("LOBBY_RESULT ", "FAIL" if failed else "PASS")
