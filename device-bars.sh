set -e
. ./helpers.sh
model=pixel_2
if [ "$KEY" = 36 ]; then model=pixel_6; fi
emulator_start "system-images;android-$KEY;google_apis;x86_64" "$model" || exit 1
adb shell settings put secure immersive_mode_confirmations confirmed
adb shell settings put global hide_error_dialogs 1
if [ "$KEY" = 36 ]; then
    adb shell cmd overlay enable-exclusive --category com.android.internal.systemui.navbar.gestural
fi
sleep 5
adb shell wm size
result=0
bash edges.sh out/edges.apk dev || result=1
adb shell am force-stop app.blazium.edges
for mode in window full; do
    python3 -u back.py "$KEY" dev "out/$mode.apk" "$mode" strict || result=1
done
exit "$result"
