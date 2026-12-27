#!/bin/bash
set -eo pipefail
. ./helpers.sh
RUN=52099313508
editor
gh release download v0.9.155 -R blazium-games/blazium -p Blazium_v0.9.155_export_templates.tpz
unset GH_TOKEN
mkdir -p tpl
unzip -Z1 Blazium_v0.9.155_export_templates.tpz | grep -E 'android|version.txt' || true
unzip -jo Blazium_v0.9.155_export_templates.tpz '*android_debug.apk' '*android_release.apk' '*android_source.zip' -d tpl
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
