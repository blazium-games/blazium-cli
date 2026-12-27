extends ColorRect
## Makes the calls of each portal class, and prints what comes back.

# Names the class, as a game does. This does not compile when the Web build has no class Discord.
var discord: Object = null

func say(what: String) -> void:
	print("GAME ", what)


func _ready() -> void:
	for host: Object in [YouTube, Telegram, Meta, discord, Newgrounds, GameDistribution]:
		if host == null:
			continue
		var id := host.get_class()
		host.connect("paused", func(): say(id + " paused"))
		host.connect("resumed", func(): say(id + " resumed"))
		host.connect("result", func(json: String): say(id + " result " + json))
	YouTube.audio_enabled.connect(func(on: bool): say("audio " + str(on)))
	say("start youtube=%s telegram=%s meta=%s discord=%s" % [YouTube.is_on_host(), Telegram.is_on_host(), Meta.is_on_host(), discord.is_on_host() if discord else "class missing"])
	if Meta.is_on_host():
		say("at start: id %s locale %s" % [Meta.get_player_id(), Meta.get_locale()])
	await get_tree().create_timer(1.0).timeout
	if YouTube.is_on_host():
		YouTube.send_first_frame()
		YouTube.game_ready()
		say("language [%s] audio %s" % [YouTube.get_language(), YouTube.is_audio_enabled()])
		YouTube.load_data()
		await get_tree().create_timer(0.5).timeout
		YouTube.save_data("level 3")
		YouTube.send_score(7)
		YouTube.request_interstitial_ad()
		await get_tree().create_timer(0.5).timeout
		YouTube.request_rewarded_ad("extra-life")
		await get_tree().create_timer(0.5).timeout
		YouTube.request_rewarded_ad("")
	elif Telegram.is_on_host():
		say("viewport %s" % Telegram.get_viewport())
		say("area %s" % Telegram.get_safe_area())
		say("init %s theme %s" % [Telegram.get_init_data(), Telegram.get_theme()])
		Telegram.request_fullscreen()
		Telegram.send_data("")
		Telegram.send_data("score 5")
	elif Meta.is_on_host():
		say("player [%s] [%s] locale %s context %s entry %s" % [Meta.get_player_id(), Meta.get_player_name(), Meta.get_locale(), Meta.get_context_id(), Meta.get_entry_point_data()])
	elif discord and discord.is_on_host():
		discord.embedded_ready()
		say("before sign-in [%s]" % discord.get_username())
		discord.set_activity("In a level", "Level 3")
		var client: Object = ClassDB.instantiate("DiscordEmbeddedAppClient")
		await client.call("is_ready").finished
		say("client is ready")
		client.call("authenticate", "TOKEN")
		await get_tree().create_timer(1.0).timeout
		say("after sign-in [%s] %s" % [discord.get_username(), discord.get_user_id()])
	elif GameDistribution.is_on_host():
		GameDistribution.show_rewarded()
	elif Newgrounds.is_on_host():
		Newgrounds.unlock_medal(11)
		Newgrounds.submit_score("22", 500)
		Newgrounds.cloud_save("1", "level 3")
		await get_tree().create_timer(1.5).timeout
		Newgrounds.cloud_load("1")
	say("events")
	await get_tree().create_timer(2.5).timeout
	say("end")
