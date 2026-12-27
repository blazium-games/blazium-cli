#!/bin/bash
set -eo pipefail
. ./helpers.sh
RUN=52100829982
editor
gh run download 52091601552 -R blazium-games/blazium -n android-template-arm64 -D arm64
gh run download 52092189148 -R blazium-games/blazium-cli -n exports -D previous
unset GH_TOKEN
mkdir -p tpl
cp arm64/android_source.zip tpl/
# Use the clean template resources with x86_64 native libraries from the matching export.
python3 - <<'PY'
from zipfile import ZipFile
with ZipFile("arm64/android_release.apk") as template, ZipFile("previous/play.apk") as apk, ZipFile("tpl/android_debug.apk","w") as out:
    for f in template.infolist():
        if not f.filename.startswith(("lib/","META-INF/")):
            out.writestr(f.filename,template.read(f),compress_type=f.compress_type)
    for f in apk.infolist():
        if f.filename.startswith("lib/x86_64/"):
            out.writestr(f.filename,apk.read(f),compress_type=f.compress_type)
PY
cp tpl/android_debug.apk tpl/android_release.apk
unzip -Z1 tpl/android_debug.apk | grep 'lib/x86_64/'
P="$ROOT/t/tv/game"
sed -i -e 's/armeabi-v7a=true/armeabi-v7a=false/' -e 's/arm64-v8a=true/arm64-v8a=false/' -e 's/x86_64=false/x86_64=true/' -e 's/use_gradle_build=true/use_gradle_build=false/' -e 's/export_format=1/export_format=0/' "$P/export_presets.cfg"
printf 'custom_template/debug="%s/tpl/android_debug.apk"\ncustom_template/release="%s/tpl/android_release.apk"\n' "$ROOT" "$ROOT" >> "$P/export_presets.cfg"
sed -i '/^\[editor_plugins\]/,$d' "$P/project.godot"
android "$P"
printf 'export/android/debug_keystore = "/tmp/k.jks"\nexport/android/debug_keystore_user = "test"\nexport/android/debug_keystore_pass = "testtest"\n' >> "$F"
mkdir -p "$P/addons/runcheck"
cp deploy.gd "$P/addons/runcheck/"
printf '[plugin]\nname="DeployCheck"\ndescription="Smoke test"\nauthor="QA"\nversion="1"\nscript="deploy.gd"\n' > "$P/addons/runcheck/plugin.cfg"
printf '\n[editor_plugins]\nenabled=PackedStringArray("res://addons/runcheck/plugin.cfg")\n' >> "$P/project.godot"
S=$(ls -d "$ANDROID_HOME"/cmdline-tools/*/bin | head -1)
"$S/sdkmanager" --list > images.txt
image=$(awk '/system-images;android-(35|36);.*16k.*;x86_64/ {print $1}' images.txt | sort -u | tail -1)
emulator_start "$image" pixel_6
adb shell settings put secure immersive_mode_confirmations confirmed
adb shell settings put global hide_error_dialogs 1
adb shell getconf PAGE_SIZE | grep 16384
adb logcat -c
timeout 205 "$X" --editor --path "$P" --rendering-method gl_compatibility --audio-driver Dummy --verbose > "$ROOT/editor.log" 2>&1 &
pid=$!
trap 'kill "$pid" 2>/dev/null || true' EXIT
for i in $(seq 175); do
    adb logcat -d > device.log
    grep -q UPGRADE_READY device.log && break
    kill -0 "$pid" || break
    sleep 1
done
grep -E 'DEPLOY_|SCRIPT ERROR|ERROR:|Performing .*Install|--no-incremental|Unable to|Failed to export|Export failed' editor.log | tail -40 || true
grep -E 'Fatal signal|UPGRADE_READY' device.log | tail -15 || true
grep -q DEPLOY_SELECT editor.log
grep -q UPGRADE_READY device.log
adb exec-out screencap -p | convert - -resize 600x jpg:- | base64 -w 3000 | sed 's/^/SHOT /'
