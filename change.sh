#!/bin/bash
# change.sh APP IMAGE: change settings of the device while the game starts and while it runs
P=app.blazium.pagesize; mkdir -p avd shots
export ANDROID_AVD_HOME=$PWD/avd; S=$(ls -d $ANDROID_HOME/cmdline-tools/*/bin | head -1); export PATH=$S:$ANDROID_HOME/platform-tools:$ANDROID_HOME/emulator:$PATH
echo 'KERNEL=="kvm", GROUP="kvm", MODE="0666", OPTIONS+="static_node=kvm"' | sudo tee /etc/udev/rules.d/99-kvm.rules >/dev/null; sudo udevadm control --reload-rules; sudo udevadm trigger --name-match=kvm
I="system-images;android-$2;x86_64"; sdkmanager "emulator" "$I" < /dev/null > sdk.txt 2>&1; echo no | avdmanager create avd -n p -k "$I" -d pixel_6 2>&1 | tail -1
boot() {
  adb emu kill > /dev/null 2>&1; sleep 6
  (emulator -avd p -wipe-data -no-window -no-audio -no-boot-anim -no-snapshot -gpu swiftshader_indirect -memory 4096 > shots/emu.log 2>&1 &)
  timeout 300 adb wait-for-device || return 1
  for i in $(seq 100); do [ "$(adb shell getprop sys.boot_completed 2>/dev/null | tr -d '\r')" = 1 ] && break; sleep 4; done
  adb root > /dev/null; sleep 5; timeout 60 adb wait-for-device; adb shell setprop bionic.linker.16kb.app_compat.enabled false; adb shell setprop pm.16kb.app_compat.disabled true
  adb shell settings put secure immersive_mode_confirmations confirmed
}
O=com.android.internal.systemui.navbar.threebutton; A=$1; K="$1 $(echo $2 | tr ';' ' ')"
go() { adb shell am force-stop $P; adb logcat -c; adb shell monkey -p $P -c android.intent.category.LAUNCHER 1 > /dev/null 2>&1; }
frame() { for i in $(seq 25); do adb logcat -d | grep -q "T348 frame 120" && return 0; sleep 2; done; return 1; }
res() { # name, process id before
  sleep 14; adb shell input tap 900 500; sleep 1; adb exec-out screencap -p > "shots/$1.png"; L="shots/$1.log"; adb logcat -d > "$L"; N=$(adb shell pidof $P | tr -d '\r'); F=$(adb shell dumpsys activity activities | grep -m1 "topResumedActivity\|mResumedActivity" | grep -c $P); a=$(adb logcat -d | grep -c "T348 frame"); sleep 6; b=$(adb logcat -d | grep -c "T348 frame")
  if [ -z "$N" ]; then R=CLOSED; elif [ "$b" -le "$a" ]; then R="OPEN BUT STANDS STILL"; elif [ -n "$2" ] && [ "$N" != "$2" ]; then R="started again"; elif [ $(grep -c "T348 start$\|T348 start " "$L") -gt 1 ] || grep -q "T348 start the app again" "$L"; then R="started again"; else R="goes on"; fi
  if [ "$R" != "goes on" ] || [ "$F" != 1 ] || ! grep -q "T348 tap" "$L" || grep -Eq "Destroying BlaziumActivity|Force quitting|FATAL EXCEPTION: main" "$L"; then echo "FAILED $1"; failed=1; fi
  echo "RESULT $K | $1 | $R | in front $F | activity destroyed $(grep -c 'Destroying BlaziumActivity' "$L") | force quit $(grep -c 'Force quitting' "$L") | exceptions $(grep -c 'FATAL EXCEPTION: main' "$L")"
}
failed=0; boot || exit 1; sleep 60; adb install -r v/$A.apk | tail -1; echo "launcher entries: $(adb shell cmd package query-activities --brief -a android.intent.action.MAIN -c android.intent.category.LAUNCHER $P | grep -c /)"
go; frame; res "no change" ""
[ $A = rm ] && exit $failed
for t in 0.3 0.8 1.3 1.8 2.5; do adb shell cmd overlay disable $O; sleep 4; go; sleep $t; adb shell cmd overlay enable $O || exit 1; adb shell cmd overlay list | grep -F "[x] $O" || exit 1; res "start, overlay after $t s" ""; done
run() { # name, change, back
  go; frame; I=$(adb shell pidof $P | tr -d '\r'); adb logcat -c; eval "$2"; res "running, $1" "$I"; adb shell am force-stop $P; eval "$3"; sleep 4; }
run "navigation bar" "adb shell cmd overlay disable $O" "adb shell cmd overlay enable $O"
run "font size" "adb shell settings put system font_scale 1.3" "adb shell settings put system font_scale 1.0"
run "bold text" "adb shell settings put secure font_weight_adjustment 300" "adb shell settings put secure font_weight_adjustment 0"
run "dark mode" "adb shell cmd uimode night yes" "adb shell cmd uimode night no"
run "display size" "adb shell wm density 360" "adb shell wm density reset"
run "app language" "adb shell cmd locale set-app-locales $P --locales de-DE" "adb shell cmd locale set-app-locales $P --locales ''"
exit $failed
