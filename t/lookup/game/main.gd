extends Node
# -- host=<name> quit=<ms> count=<n>
func _ready():
	var a := {"host": "", "quit": "100", "count": "1"}
	for s in OS.get_cmdline_user_args():
		var p := s.split("=", true, 1); a[p[0]] = p[1]
	if a.host != "":
		for i in int(a.count):
			var r := HTTPRequest.new(); add_child(r)
			r.request("http://%s:9/" % (a.host if i == 0 else "n%d-%s" % [i, a.host]))
	print("CHECK ready")
	await get_tree().create_timer(int(a.quit) / 1000.0).timeout
	print("CHECK quit"); get_tree().quit()
