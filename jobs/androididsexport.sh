editor; mkdir -p idapks; android t/androidids/game; cd t/androidids
for k in on off; do [ $k = off ] && sed -i 's#^crash_reporter/capture_context=true#crash_reporter/capture_context=false#' game/project.godot; "$X" --headless --path game --export-release Android "$ROOT/idapks/$k.apk" > "$ROOT/out/$k.txt" 2>&1; errs "$ROOT/out/$k.txt"; done
[ -f "$ROOT/idapks/on.apk" ] && [ -f "$ROOT/idapks/off.apk" ] || r 565 ERROR "the test game for the crash IDs was not exported to Android"
