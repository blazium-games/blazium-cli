# emu.sh <image> <device> <memory>: starts one emulator and waits for it.
set +e
echo 'KERNEL=="kvm", GROUP="kvm", MODE="0666", OPTIONS+="static_node=kvm"' | sudo tee /etc/udev/rules.d/99-kvm.rules >/dev/null; sudo udevadm control --reload-rules; sudo udevadm trigger --name-match=kvm
export ANDROID_AVD_HOME=$PWD/avd; mkdir -p avd shots; S=$(ls -d $ANDROID_HOME/cmdline-tools/*/bin | head -1); export PATH=$S:$ANDROID_HOME/platform-tools:$ANDROID_HOME/emulator:$PATH
sdkmanager "emulator" "$1" < /dev/null > shots/sdk.txt 2>&1; echo no | avdmanager create avd -n p -k "$1" -d $2 2>&1 | tail -1
adb start-server
(emulator -avd p -no-window -no-audio -no-boot-anim -no-snapshot -gpu swiftshader_indirect -memory $3 > shots/emu.log 2>&1 &)
timeout 300 adb wait-for-device || { tail -20 shots/emu.log; exit 1; }
for i in $(seq 100); do [ "$(adb shell getprop sys.boot_completed | tr -d '\r')" = 1 ] && break; sleep 4; done
echo "Android $(adb shell getprop ro.build.version.release)"
