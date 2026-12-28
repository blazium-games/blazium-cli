ROOT=$PWD
editor() {
  local editor_zip="BlaziumEditor_v0.9.182_linux.x86_64.zip"
  local template_zip="Blazium_v0.9.182_export_templates.tpz"
  local repo="blazium-games/blazium"
  gh api "repos/$repo/releases/tags/v0.9.182" > release.json
  for name in "$editor_zip" "$template_zip"; do
    expected=$(jq -er --arg name "$name" '.assets[]|select(.name==$name and .state=="uploaded")|.digest|select(startswith("sha256:"))|ltrimstr("sha256:")' release.json)
    gh release download v0.9.182 -R "$repo" -p "$name"
    echo "$expected  $name" | sha256sum -c -
  done
  unset GH_TOKEN
  unzip -q "$editor_zip" -d ed
  mkdir tpl
  python3 - "$template_zip" <<'PY'
import sys,zipfile,shutil
from pathlib import Path
with zipfile.ZipFile(sys.argv[1]) as archive:
    print([n for n in archive.namelist() if 'android' in n.lower()][:25])
    for name in ('android_debug.apk','android_release.apk','android_source.zip'):
        entries=[n for n in archive.namelist() if Path(n).name==name]
        if not entries and name!='android_debug.apk':
            continue
        assert len(entries)==1, (name,entries)
        with archive.open(entries[0]) as src, Path('tpl',name).open('wb') as dst:
            shutil.copyfileobj(src,dst)
PY
  unzip -Z1 tpl/android_debug.apk | grep 'lib/x86_64/'
  X=$(find "$ROOT/ed" -type f -iname "BlaziumEditor*" -size +50M | head -1)
  test -n "$X"
  chmod +x "$X"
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
  cp tpl/* "$TD/"
}
emulator_start() { # image, device
  echo 'KERNEL=="kvm", GROUP="kvm", MODE="0666", OPTIONS+="static_node=kvm"' | sudo tee /etc/udev/rules.d/99-kvm.rules >/dev/null; sudo udevadm control --reload-rules; sudo udevadm trigger --name-match=kvm
  export ANDROID_AVD_HOME=$PWD/avd; mkdir -p avd shots; S=$(ls -d $ANDROID_HOME/cmdline-tools/*/bin | head -1); export PATH=$S:$ANDROID_HOME/platform-tools:$ANDROID_HOME/emulator:$PATH
  sdkmanager "emulator" "$1" < /dev/null > sdk.txt 2>&1 || tail -3 sdk.txt; echo no | avdmanager create avd -n p -k "$1" -d "$2" 2>&1 | tail -1
  adb kill-server > /dev/null 2>&1; adb start-server > /dev/null 2>&1; ls -la ~/.android/adbkey.pub
  (emulator -avd p -no-window -no-audio -no-boot-anim -no-snapshot -gpu swiftshader_indirect -memory 4096 > shots/emu.log 2>&1 &)
  timeout 190 adb wait-for-device || { tail -20 shots/emu.log; return 1; }
  for i in $(seq 150); do [ "$(adb shell getprop sys.boot_completed | tr -d '\r')" = 1 ] && return 0; sleep 4; done; adb devices; tail -15 shots/emu.log; return 1
}
