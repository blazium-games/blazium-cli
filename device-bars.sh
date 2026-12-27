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
bash edges.sh out/edges.apk dev
