#!/bin/bash
# start.sh fresh APP SHARD | warm
P=app.blazium.pagesize; mkdir -p avd shots
export ANDROID_AVD_HOME=$PWD/avd; S=$(ls -d $ANDROID_HOME/cmdline-tools/*/bin | head -1); export PATH=$S:$ANDROID_HOME/platform-tools:$ANDROID_HOME/emulator:$PATH
echo 'KERNEL=="kvm", GROUP="kvm", MODE="0666", OPTIONS+="static_node=kvm"' | sudo tee /etc/udev/rules.d/99-kvm.rules >/dev/null; sudo udevadm control --reload-rules; sudo udevadm trigger --name-match=kvm
I="system-images;android-36;google_apis_ps16k;x86_64"; sdkmanager "emulator" "$I" < /dev/null > sdk.txt 2>&1; echo no | avdmanager create avd -n p -k "$I" -d pixel_6 2>&1 | tail -1
boot() {
  adb emu kill > /dev/null 2>&1; sleep 6
  (emulator -avd p -wipe-data -no-window -no-audio -no-boot-anim -no-snapshot -gpu swiftshader_indirect -memory 4096 > shots/emu.log 2>&1 &)
  timeout 300 adb wait-for-device || return 1
  for i in $(seq 100); do [ "$(adb shell getprop sys.boot_completed 2>/dev/null | tr -d '\r')" = 1 ] && break; sleep 4; done
  adb root > /dev/null; sleep 5; timeout 60 adb wait-for-device; adb shell setprop bionic.linker.16kb.app_compat.enabled false; adb shell setprop pm.16kb.app_compat.disabled true
  adb shell settings put secure immersive_mode_confirmations confirmed
}
go() { adb shell am force-stop $P; adb logcat -c; adb shell monkey -p $P -c android.intent.category.LAUNCHER 1 > /dev/null 2>&1; }
wait_frame() { for i in $(seq 30); do adb logcat -d | grep -q "T348 frame 120\|Force quitting\|FATAL EXCEPTION: main" && break; sleep 2; done; sleep 2; }
res() {
  L=shots/$1.log; adb logcat -d > $L; adb shell dumpsys activity exit-info $P > shots/$1.exit.txt; T=$(adb shell ls /data/tombstones 2>/dev/null | grep -vc '\.pb')
  if [ -z "$(adb shell pidof $P)" ]; then R="DEAD"; elif grep -q "T348 frame 120" $L; then R="runs"; else R="ALIVE, NO FRAME"; fi
  echo "RESULT $1: $R | pages $(adb shell getconf PAGE_SIZE | tr -d '\r') | engine starts $(grep -c 'T348 start' $L) | activity destroyed $(grep -c 'Destroying BlaziumActivity' $L) | force quit $(grep -c 'Force quitting' $L) | tombstones $T | exit: $(grep -m1 -o 'reason=[^)]*)' shots/$1.exit.txt | tr -d '\r') $(grep -m1 -o 'status=[0-9]*' shots/$1.exit.txt)"
  [ "$R" = DEAD ] && adb pull /data/tombstones shots/$1.tomb > /dev/null 2>&1
}
f() { [ $1 = new ] && find new -name plain.apk || find pub -name file.apk; }
if [ $1 = fresh ]; then
  for n in 1 2 3 4 5; do boot || { echo "RESULT $2-boot$3$n: NO BOOT"; continue; }; adb install -r $(f $2) | tail -1; go; wait_frame; res $2-boot$3$n; done
else
  boot; sleep 60; O=com.android.internal.systemui.navbar.threebutton
  for a in new pub; do adb install -r $(f $a) | tail -1
    for n in 1 2 3 4 5 6 7 8; do go; wait_frame; res $a-warm$n; done
    for t in 0.3 0.8 1.3 1.8 2.5; do adb shell cmd overlay disable $O; sleep 4; go; sleep $t; adb shell cmd overlay enable $O; wait_frame; res $a-overlay$t; done
    adb uninstall $P > /dev/null; done
fi
exit 0
