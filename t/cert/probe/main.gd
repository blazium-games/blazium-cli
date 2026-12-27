extends Node
func _ready() -> void:
	for t: Array in [["internet", "https://github.com/robots.txt"], ["signed by the large root", "https://localhost:8443/"], ["wrong host name", "https://localhost:8444/"], ["unknown certificate", "https://localhost:8445/"]]:
		for threads: bool in [false, true]:
			var h := HTTPRequest.new()
			h.timeout = 20.0
			h.use_threads = threads
			add_child(h)
			var err := h.request(t[1])
			if err != OK:
				print("PROBE ", t[0], ": refused, start ", err)
				continue
			var r: Array = await h.request_completed
			print("PROBE ", t[0], ": ", "connected, http %d" % r[1] if r[0] == 0 else "refused, result %d" % r[0])
	print("PROBE end")
	get_tree().quit()
