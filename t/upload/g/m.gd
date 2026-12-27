extends Node
func _ready() -> void:
	for size: int in [60000, 240000, 1000000, 3000000]:
		var body := PackedByteArray()
		body.resize(size)
		body.fill(7)
		for threads: bool in [true, false]:
			var h := HTTPRequest.new()
			h.use_threads = threads
			h.timeout = 60.0
			h.set_tls_options(TLSOptions.client_unsafe())
			add_child(h)
			h.request_raw("https://127.0.0.1:8443/", [], HTTPClient.METHOD_POST, body)
			var r: Array = await h.request_completed
			var text: String = r[3].get_string_from_utf8()
			print("UPLOAD %s HTTPRequest use_threads=%s: %s (result %d)" % [size, threads, "arrives" if text == "%d True" % size else "FAILS", r[0]])
			h.queue_free()
		var c := HTTPClient.new()
		c.blocking_mode_enabled = true
		c.connect_to_host("127.0.0.1", 8443, TLSOptions.client_unsafe())
		while c.get_status() in [HTTPClient.STATUS_CONNECTING, HTTPClient.STATUS_RESOLVING]:
			c.poll()
		var e := c.request_raw(HTTPClient.METHOD_POST, "/", [], body)
		while e == OK and c.get_status() == HTTPClient.STATUS_REQUESTING:
			c.poll()
		var got := PackedByteArray()
		while c.get_status() == HTTPClient.STATUS_BODY:
			c.poll()
			got += c.read_response_body_chunk()
		print("UPLOAD %s HTTPClient blocking: %s (error %d)" % [size, "arrives" if got.get_string_from_utf8() == "%d True" % size else "FAILS", e])
	print("UPLOAD end")
	get_tree().quit()
