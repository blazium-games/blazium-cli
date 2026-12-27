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
    adb shell settings get secure navigation_mode
    adb shell dumpsys window | grep -Ei 'mCurrentFocus|mFocusedApp|backcallback|backinvoked|systemgestureexclusion' | head -25 || true
    adb shell input -d 0 touchscreen swipe 1200 0 1200 200 150
    sleep 0.5
    for swipe in "2390 670 1650 670 300" "2390 670 1650 670 150" "5 300 650 300 300"; do
        adb shell input -d 0 touchscreen swipe $swipe
        sleep 1
        adb logcat -d > shots/gesture.log
        if grep UPGRADE_BACK shots/gesture.log; then exit 0; fi
        adb shell dumpsys window | grep -E "mCurrentFocus|mFocusedApp" | head -2 || true
        adb exec-out screencap -p | convert - -resize 480x -quality 65 jpg:- | base64 -w 3000 | sed 's/^/AFTER /'
    done
    adb shell dumpsys activity service com.android.systemui/.SystemUIService EdgeBackGestureHandler | grep -Ei 'gesture|exclude|allow|reject' | tail -20 || true
    grep -Ei 'onback|backinvok|edgeback|backgesture|backnavigation|UPGRADE_|FATAL EXCEPTION' shots/gesture.log | tail -20 || true
    adb shell am start -a android.settings.DISPLAY_SETTINGS
    sleep 4
    adb shell dumpsys window | grep mCurrentFocus | head -1 || true
    adb shell input -d 0 touchscreen swipe 2 700 680 700 250
    sleep 2
    adb shell dumpsys window | grep mCurrentFocus | head -1 || true
    exit 1
    ;;
esac
