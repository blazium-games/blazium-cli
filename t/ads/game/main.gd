extends ColorRect
## Plays the calls of the docs on whichever portal the export is for, and prints what comes back.

func say(what: String) -> void:
	print("GAME ", what)


func _ready() -> void:
	for host: Object in [Poki, CrazyGames, Newgrounds]:
		var id := host.get_class()
		host.paused.connect(func(): say(id + " paused"))
		host.resumed.connect(func(): say(id + " resumed"))
		host.result.connect(func(json: String): say(id + " result " + json))
	Portal.signed_in.connect(func(player: String): say("portal name " + player))
	Portal.ad_finished.connect(func(rewarded: bool): say("portal ad " + str(rewarded)))
	say("start poki=%s crazygames=%s newgrounds=%s" % [Poki.is_on_host(), CrazyGames.is_on_host(), Newgrounds.is_on_host()])
	await get_tree().create_timer(1.0).timeout
	if Poki.is_on_host():
		Poki.gameplay_start()
		Poki.gameplay_stop()
		Poki.commercial_break()
		say("poki done " + await Poki.break_done)
		Poki.rewarded_break()
		say("poki done " + await Poki.break_done)
		Poki.gameplay_start()
	elif CrazyGames.is_on_host():
		say("environment " + CrazyGames.get_environment())
		CrazyGames.gameplay_start()
		CrazyGames.gameplay_stop()
		CrazyGames.request_midgame_ad()
		await CrazyGames.result
		CrazyGames.request_rewarded_ad()
		await CrazyGames.result
		CrazyGames.gameplay_start()
	elif Newgrounds.is_on_host():
		Newgrounds.log_in()
		await Newgrounds.result
		Newgrounds.unlock_medal(11)
		Newgrounds.submit_score("22", 500)
		Newgrounds.cloud_save("1", "level 3")
		await get_tree().create_timer(1.5).timeout
		Newgrounds.cloud_load("1")
	else:
		say("portal name " + Portal.player_name)
		Portal.submit_score("first-win", 40)
		Portal.show_ad(true)
	await get_tree().create_timer(2.0).timeout
	say("end")
