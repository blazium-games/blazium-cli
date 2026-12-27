ROOT=$PWD
RUN=52091601552
editor() {
  local a=linux-editor${1:+-mono}; for i in $(seq 55); do gh run download $RUN -R blazium-games/blazium -n $a -D "$ROOT/ed" 2>/dev/null && break; sleep 120; done
  X=$(find "$ROOT/ed" -type f -name "blazium.linuxbsd.editor*" ! -path "*/obj/*" ! -name "*.a" -size +50M | head -1); [ -n "$X" ] || { echo "no editor"; find "$ROOT/ed" -type f | head -20; exit 3; }; chmod +x "$X"
  touch "$(dirname "$X")/._sc_" "$(dirname "$X")/_sc_"
  TV=$("$X" --version | tail -1 | tr -d '\r' | sed -E 's/ .*//; s/\.[0-9a-f]{7,}$//'); echo "EDITOR $("$X" --version | tail -1), templates $TV"
  TD="$(dirname "$X")/editor_data/export_templates/$TV"; mkdir -p "$TD"; printf '%s' "$TV" > "$TD/version.txt"
}
android() { # settings, key and templates for Android exports
  timeout 180 "$X" --headless --editor --path "$1" --quit > /dev/null 2>&1
  local e; e=$(dirname "$X")/editor_data; F=$(find "$e" -name "editor_settings*.tres" | head -1); [ -n "$F" ] || { F=$e/editor_settings-4.3.tres; printf '[gd_resource type="EditorSettings" format=3]\n\n[resource]\n' > "$F"; }
  printf 'export/android/java_sdk_path = "%s"\nexport/android/android_sdk_path = "%s"\n' "$JAVA_HOME_17_X64" "$ANDROID_HOME" >> "$F"
  keytool -genkeypair -keystore /tmp/k.jks -alias test -storepass testtest -keypass testtest -keyalg RSA -keysize 2048 -validity 9000 -dname "CN=Test" 2>/dev/null
  export GODOT_ANDROID_KEYSTORE_RELEASE_PATH=/tmp/k.jks GODOT_ANDROID_KEYSTORE_RELEASE_USER=test GODOT_ANDROID_KEYSTORE_RELEASE_PASSWORD=testtest
  for f in android_release.apk android_debug.apk android_source.zip; do cp "tpl/$f" "$TD/"; done
}
emulator_start() { # image, device
  echo 'KERNEL=="kvm", GROUP="kvm", MODE="0666", OPTIONS+="static_node=kvm"' | sudo tee /etc/udev/rules.d/99-kvm.rules >/dev/null; sudo udevadm control --reload-rules; sudo udevadm trigger --name-match=kvm
  export ANDROID_AVD_HOME=$PWD/avd; mkdir -p avd shots; S=$(ls -d $ANDROID_HOME/cmdline-tools/*/bin | head -1); export PATH=$S:$ANDROID_HOME/platform-tools:$ANDROID_HOME/emulator:$PATH
  sdkmanager "emulator" "$1" < /dev/null > sdk.txt 2>&1 || tail -3 sdk.txt; echo no | avdmanager create avd -n p -k "$1" -d "$2" 2>&1 | tail -1
  adb kill-server > /dev/null 2>&1; adb start-server > /dev/null 2>&1; ls -la ~/.android/adbkey.pub
  (emulator -avd p -no-window -no-audio -no-boot-anim -no-snapshot -gpu swiftshader_indirect -memory 4096 > shots/emu.log 2>&1 &)
  timeout 300 adb wait-for-device || { tail -20 shots/emu.log; return 1; }
  for i in $(seq 150); do [ "$(adb shell getprop sys.boot_completed | tr -d '\r')" = 1 ] && return 0; sleep 4; done; adb devices; tail -15 shots/emu.log; return 1
}
