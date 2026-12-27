#!/bin/bash
set -eo pipefail
. ./helpers.sh
case "$1" in
export)
    editor
    mkdir -p tpl out
    cp e/bin/android_release.apk tpl/
    cp tpl/android_release.apk tpl/android_debug.apk
    cp e/bin/android_source.zip tpl/
    android t/tv/game
    gh release download -R blazium-games/blazium-cli -p blazium-cli-linux-x86_64 -D /tmp
    chmod +x /tmp/blazium-cli-linux-x86_64
    unset GH_TOKEN
    cd t/tv
    cp game/export_presets.cfg original.cfg
    sed -i -e 's/armeabi-v7a=true/armeabi-v7a=false/' -e 's/arm64-v8a=true/arm64-v8a=false/' -e 's/x86_64=false/x86_64=true/' -e 's/use_gradle_build=true/use_gradle_build=false/' -e 's/export_format=1/export_format=0/' game/export_presets.cfg
    "$X" --headless --path game --export-release Tv "$ROOT/out/play.apk" > "$ROOT/out/apk.log" 2>&1 || tail -40 "$ROOT/out/apk.log"
    test -s "$ROOT/out/play.apk"
    "$ANDROID_HOME/build-tools/36.0.0/zipalign" -c -P 16 4 "$ROOT/out/play.apk" || echo "Check APK alignment in emulator job"
    sed 's/armeabi-v7a=true/armeabi-v7a=false/' original.cfg > game/export_presets.cfg
    unzip -p "$ROOT/arm/android_source.zip" version.txt || true
    cp "$ROOT/arm/android_source.zip" "$TD/"
    "$X" --headless --path game --install-android-build-template --export-release Tv "$ROOT/out/tv.aab" > "$ROOT/out/tv.log" 2>&1 || tail -45 "$ROOT/out/tv.log"
    cd "$ROOT/out"
    test -s tv.aab
    result=0
    for target in google-play android-tv; do
        /tmp/blazium-cli-linux-x86_64 deploy check --for "$target" tv.aab | tee "$target.txt" || result=1
    done
    exit "$result"
    ;;
device)
    S=$(ls -d "$ANDROID_HOME"/cmdline-tools/*/bin | head -1)
    image="system-images;android-36;google_apis;x86_64"
    if [ "$PAGE" = 16384 ]; then
        "$S/sdkmanager" --list > images.txt
        image=$(awk '/system-images;android-(35|36);.*16k.*;x86_64/ {print $1}' images.txt | sort -u | tail -1)
        test -n "$image"
    fi
    echo "$image"
    emulator_start "$image" pixel_6 || exit 1
    page=$(adb shell getconf PAGE_SIZE | tr -d '\r')
    echo "PAGE_SIZE=$page"
    test "$page" = "$PAGE"
    adb shell settings put secure immersive_mode_confirmations confirmed
    adb shell settings put global hide_error_dialogs 1
    adb shell cmd overlay enable-exclusive --category com.android.internal.systemui.navbar.gestural || true
    adb install --no-incremental -r out/play.apk
    adb shell dumpsys package app.blazium.tvtest | grep 'targetSdk=36'
    for i in 1; do
        adb shell am force-stop app.blazium.tvtest
        adb logcat -c
        adb shell monkey -p app.blazium.tvtest -c android.intent.category.LAUNCHER 1 > /dev/null
        for j in $(seq 75); do adb logcat -d > "shots/open$i.log"; grep -q UPGRADE_READY "shots/open$i.log" && break; sleep 1; done
        grep UPGRADE_READY "shots/open$i.log" || { grep -E 'tvtest|blazium|FATAL|AndroidRuntime|linker|SIGSEGV|[Cc]rash|UnsatisfiedLink|dlopen' "shots/open$i.log" | tail -85; exit 1; }
    done
    sleep 2
    adb exec-out screencap -p > shots/screen.png
    convert shots/screen.png -resize 640x -quality 85 jpg:- | base64 -w 3000 | sed 's/^/SHOT /'
    adb shell input keyevent 4
    sleep 3
    adb logcat -d > shots/back.log
    grep UPGRADE_BACK shots/back.log
    # This fixture keeps SceneTree.quit_on_go_back at its default true.
    adb shell am force-stop app.blazium.tvtest
    adb logcat -c
    adb shell monkey -p app.blazium.tvtest -c android.intent.category.LAUNCHER 1 > /dev/null
    for j in $(seq 75); do adb logcat -d > shots/reopen.log; grep -q UPGRADE_READY shots/reopen.log && break; sleep 1; done
    grep UPGRADE_READY shots/reopen.log
    sleep 2
    adb shell settings get secure navigation_mode
    adb shell dumpsys window | grep -E "mCurrentFocus|mFocusedApp" | head -4 || true
    for swipe in "1 540 510 540 210" "1 540 510 540 210" "2399 360 1700 360 180" "2399 360 1700 360 180"; do
        echo "Touchscreen swipe $swipe"
        adb shell input touchscreen swipe $swipe
        sleep 2
        adb logcat -d > shots/gesture.log
        if grep UPGRADE_BACK shots/gesture.log; then exit 0; fi
        adb shell pidof app.blazium.tvtest || break
    done
    grep -E 'Back|[Gg]esture|tvtest' shots/gesture.log | tail -30
    exit 1
    ;;
esac
