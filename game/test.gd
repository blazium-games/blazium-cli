extends Node
# Times every frame. A window closes every 10 seconds, and its write shows in the size of the queue file.
const ROOM := 8000000
const LOOK := 300000 # Look back this far from a write: a thread can take longer than the frame that closed the window.
var start := 0
var last := 0
var count := 0
var took := PackedInt32Array()
var at := PackedInt32Array()
var writes := PackedInt32Array()
var size := -2
var path := OS.get_environment("T_FILE")
var seconds := int(OS.get_environment("T_SEC"))

func _ready() -> void:
	OS.low_processor_usage_mode = false
	took.resize(ROOM); at.resize(ROOM)
	Analytics.set_telemetry_consent({"crashes": false, "errors": false, "performance": OS.get_environment("T_CASE") != "off", "usage": true})
	print("RES allowed ", Analytics.is_category_allowed("performance"))
	await get_tree().create_timer(2.0).timeout
	start = Time.get_ticks_usec(); last = start

func _process(_d: float) -> void:
	if start == 0 or count >= ROOM:
		return
	var now := Time.get_ticks_usec()
	took[count] = now - last
	at[count] = now - start
	count += 1
	last = now
	if count % 8 == 0:
		var length := FileAccess.get_size(path) * 100000 + FileAccess.get_modified_time(path) % 100000 if FileAccess.file_exists(path) else 0
		if size != -2 and length != size:
			writes.push_back(now - start)
		size = length
	if now - start > seconds * 1000000:
		_result()

func _near(moment: int) -> float:
	var top := 0
	for i in range(at.bsearch(moment - LOOK), mini(count, at.bsearch(moment + 1))):
		top = maxi(top, took[i])
	return top / 1000.0

func _result() -> void:
	start = 0
	took.resize(count); at.resize(count)
	var hit := []; var rest := []
	for w in writes:
		hit.push_back(_near(w)); rest.push_back(_near(w + 5000000))
	var sorted := took.duplicate(); sorted.sort()
	print("RES frames=%d median=%.3f p99.9=%.3f max=%.3f size=%d" % [count, sorted[count / 2] / 1000.0, sorted[int(count * 0.999)] / 1000.0, sorted[-1] / 1000.0, FileAccess.get_size(path) if FileAccess.file_exists(path) else 0])
	for pair in [["write", hit], ["other", rest]]:
		var v: Array = pair[1]; v.sort()
		if v: print("RES %s n=%d median=%.3f p90=%.3f max=%.3f" % [pair[0], v.size(), v[v.size() / 2], v[int(v.size() * 0.9)], v[-1]])
	get_tree().quit()
