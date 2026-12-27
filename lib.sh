# Shared by all checks. Needs JOB. Only public files of the version in version.txt are downloaded.
set +e +o pipefail
ROOT=$PWD; V=$(tr -d ' \r\n' < version.txt); CDN=https://cdn.blazium.app/release/$V; GHR=https://github.com/blazium-games/blazium/releases/download/v$V
mkdir -p results out tpl
# r TICKET PASS|FAIL|ERROR TEXT. ERROR means that the check itself did not work.
r() { local t; t=$(printf '%s' "$3" | tr '\n|' '  ' | cut -c1-300); echo "RESULT|$1|$2|$t"; echo "$1|$2|$t" >> "$ROOT/results/$JOB.txt"; }
pf() { [ "$1" = 0 ] && r "$2" PASS "$3" || r "$2" FAIL "${4:-$3}"; }
dl() { curl -fsSL --retry 4 --retry-all-errors -o "$2" "$1" || { echo "NOT FOUND: $1"; return 1; }; }
cdn() { [ -f "$ROOT/tpl/$1" ] || trial "$1" "$ROOT/tpl/$1" || dl "$CDN/$1" "$ROOT/tpl/$1"; }
# trial NAME FILE: when trial.txt names a test build for NAME, take it instead of the public file.
# This proves that a check passes with a fix. Lines: NAME REPOSITORY RUN ARTIFACT FILE-PATTERN
trial() {
  local n repo run art pat f; [ -s "$ROOT/trial.txt" ] || return 1; read -r n repo run art pat <<< "$(grep "^$1 " "$ROOT/trial.txt" | tr -d '\r')"; [ -n "$n" ] || return 1
  gh run download "$run" -R "blazium-games/$repo" -n "$art" -D "$ROOT/trial/$1"; f=$(find "$ROOT/trial/$1" -type f -name "$pat" -size +5M | grep -v 'console\|\.pdb$' | sort | head -1)
  [ -n "$f" ] || { echo "TRIAL $1: no file, there is:"; find "$ROOT/trial/$1" -type f | head -20; return 1; }
  echo "TRIAL $1: $f" >&2; case "$2:$f" in *.zip:*.zip) cp "$f" "$2";; *.zip:*) (cd "$(dirname "$f")"; zip -q "$2" "$(basename "$f")");; *) cp "$f" "$2";; esac; }
unz() { mkdir -p "$2"; if command -v unzip > /dev/null; then unzip -qo "$1" -d "$2"; else 7z x -y "-o$2" "$1" > /dev/null; fi; }
# editor [mono]: the public editor in $X, its template name in $TV, its own template folder in $TD
editor() {
  local p=linux.${1:+mono.}x86_64; [ "$RUNNER_OS" = Windows ] && p=windows.${1:+mono.}64bit
  dl $GHR/BlaziumEditor_v${V}_$p.zip ed.zip && unz ed.zip ed; rm -f ed.zip
  X=$(find "$ROOT/ed" -type f -size +50M | head -1); [ -n "$X" ] || { echo "no editor"; exit 3; }; chmod +x "$X"
  touch "$(dirname "$X")/._sc_" "$(dirname "$X")/_sc_"
  local own=$X n=editor${1:+-$1}; [ "$RUNNER_OS" = Windows ] && n=$n-windows; if trial $n "$X"; then [ -z "$1" ] || { own=$(find "$ROOT/trial" -type f -name 'blazium.*editor*' ! -name '*console*' ! -name '*.pdb' -size +50M | head -1); touch "$(dirname "$own")/._sc_" "$(dirname "$own")/_sc_"; }; X=$own; chmod +x "$X"; fi # the C# editor needs the GodotSharp folder of its own build
  TV=$("$X" --version | tail -1 | tr -d '\r' | sed -E 's/ .*//; s/\.[0-9a-f]{7,}$//'); echo "EDITOR $("$X" --version | tail -1), templates $TV"
  case "$TV" in "$V"*) ;; *) echo "WRONG VERSION: wanted $V";; esac
  TD="$(dirname "$X")/editor_data/export_templates/$TV"; mkdir -p "$TD"; printf '%s' "$TV" > "$TD/version.txt"
}
# one TEMPLATE.zip: unpacks it and prints the path of the program in it
prog() { cdn "$1" >&2 && unz "$ROOT/tpl/$1" "$ROOT/tpl/${1%.zip}" >&2; local f; f=$(find "$ROOT/tpl/${1%.zip}" -type f -size +20M | head -1); chmod +x "$f"; echo "$f"; }
import() { timeout 300 "$X" --headless --path "$1" --import > /dev/null 2>&1; }
errs() { grep -aE 'SCRIPT ERROR|Parse Error|ERROR|rror:' "$1" | grep -v 'editor_settings\|EditorSettings' | head -${2:-6} | cut -c1-300; }
browser() { npm init -y > /dev/null 2>&1; npm i playwright@1.49 > /dev/null 2>&1; npx playwright install --with-deps chromium > /dev/null 2>&1; mkdir -p shots; }
android() { # settings, key and templates for Android exports
  timeout 180 "$X" --headless --editor --path "$1" --quit > /dev/null 2>&1
  local e; e=$(dirname "$X")/editor_data; F=$(find "$e" -name "editor_settings*.tres" | head -1); [ -n "$F" ] || { F=$e/editor_settings-4.8.tres; printf '[gd_resource type="EditorSettings" format=3]\n\n[resource]\n' > "$F"; }
  printf 'export/android/java_sdk_path = "%s"\nexport/android/android_sdk_path = "%s"\n' "$JAVA_HOME_17_X64" "$ANDROID_HOME" >> "$F"
  keytool -genkeypair -keystore /tmp/k.jks -alias test -storepass testtest -keypass testtest -keyalg RSA -keysize 2048 -validity 9000 -dname "CN=Test" 2>/dev/null
  export GODOT_ANDROID_KEYSTORE_RELEASE_PATH=/tmp/k.jks GODOT_ANDROID_KEYSTORE_RELEASE_USER=test GODOT_ANDROID_KEYSTORE_RELEASE_PASSWORD=testtest
  for f in android_release.apk android_debug.apk android_source.zip; do cdn $f && cp "tpl/$f" "$TD/"; done
}
emulator_start() { # image, device
  echo 'KERNEL=="kvm", GROUP="kvm", MODE="0666", OPTIONS+="static_node=kvm"' | sudo tee /etc/udev/rules.d/99-kvm.rules >/dev/null; sudo udevadm control --reload-rules; sudo udevadm trigger --name-match=kvm
  export ANDROID_AVD_HOME=$PWD/avd; mkdir -p avd shots; S=$(ls -d $ANDROID_HOME/cmdline-tools/*/bin | head -1); export PATH=$S:$ANDROID_HOME/platform-tools:$ANDROID_HOME/emulator:$PATH
  sdkmanager "emulator" "$1" < /dev/null > sdk.txt 2>&1 || tail -3 sdk.txt; echo no | avdmanager create avd -n p -k "$1" -d "$2" 2>&1 | tail -1
  adb kill-server > /dev/null 2>&1; adb start-server > /dev/null 2>&1; ls -la ~/.android/adbkey.pub
  (emulator -avd p -no-window -no-audio -no-boot-anim -no-snapshot -gpu swiftshader_indirect -memory ${EMU_MEMORY:-4096} > shots/emu.log 2>&1 &)
  timeout 300 adb wait-for-device || { tail -20 shots/emu.log; return 1; }
  for i in $(seq 150); do [ "$(adb shell getprop sys.boot_completed | tr -d '\r')" = 1 ] && return 0; sleep 4; done; adb devices; tail -15 shots/emu.log; return 1
}
