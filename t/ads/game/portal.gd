extends Node
## Ads, scores and the player's name on Kongregate, Y8 and Armor Games. Does nothing anywhere else.

signal signed_in(name_on_portal: String)
signal ad_started # Pause the game and mute the sound here.
signal ad_finished(rewarded: bool) # Also sent when no ad was shown.

var player_name := "" # Empty until somebody is signed in.

var _portal: JavaScriptObject
var _callback: JavaScriptObject # Keep this, or the browser cannot call back.


func _ready() -> void:
	if not OS.has_feature("web"):
		return
	_portal = JavaScriptBridge.get_interface("portal")
	if _portal:
		_callback = JavaScriptBridge.create_callback(_on_event)
		_portal.listen(_callback)


## Call this from a button. Browsers block a sign-in window that nobody clicked for.
func sign_in() -> void:
	if _portal:
		_portal.signIn()


## "board" is the name of a statistic on Kongregate, of a leaderboard on Y8, and of a quest on Armor Games.
func submit_score(board: String, score: int) -> void:
	if _portal:
		_portal.score(board, score)


func show_ad(rewarded := false) -> void:
	if _portal:
		_portal.ad(rewarded)
	else:
		ad_finished.emit.call_deferred(false)


func _on_event(args: Array) -> void:
	match args[0]:
		"signed_in":
			player_name = str(args[1])
			signed_in.emit(player_name)
		"ad_started":
			ad_started.emit()
		"ad_finished":
			ad_finished.emit(bool(args[1]))
