extends Node

func _init() -> void:
	if not OS.has_environment("NO_CONSENT"):
		Analytics.set_category_consent("errors", true)

func _ready() -> void:
	$Enemy.hit()
	await get_tree().create_timer(16).timeout
	get_tree().quit()
