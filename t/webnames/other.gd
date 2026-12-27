extends Node
func _ready() -> void:
	print("GAME state ", BlaziumGames.login_state())
	await get_tree().create_timer(3.0).timeout
	print("GAME state later ", BlaziumGames.login_state())
	print("GAME other end")
