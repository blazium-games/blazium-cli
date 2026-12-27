extends Node
func _ready() -> void:
	for word: String in ["reddit", "discord", "youtube", "telegram", "wechat", "douyin", "tiktok", "minigame"]:
		print("FEATURE %s %s setting %s" % [word, OS.has_feature(word), ProjectSettings.get_setting_with_override("check/value")])
	get_tree().quit()
