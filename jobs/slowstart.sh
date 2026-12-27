# A game that stands still for 8 seconds in one of its first frames. Only a slow third frame is a freeze.
editor; cp -r t/ioscrash/game slow; mkdir -p slowout slowhome
if [ "$RUNNER_OS" = Windows ]; then cdn windows_release_x86_64.exe; T=$(cygpath -m "$ROOT/tpl/windows_release_x86_64.exe"); P="Windows Desktop"; O=game.exe; path() { cygpath -m "$1"; }
else T=$(prog linux_release.x86_64.zip); P=Linux; O=game.x86_64; path() { echo "$1"; }; fi
printf '[preset.0]\nname="slow"\nplatform="%s"\nrunnable=true\nexport_filter="all_resources"\ninclude_filter=""\nexclude_filter=""\nexport_path=""\n[preset.0.options]\ncustom_template/release="%s"\nbinary_format/architecture="x86_64"\nbinary_format/embed_pck=false\napplication/modify_resources=false\n' "$P" "$T" > slow/export_presets.cfg
import slow; "$X" --headless --path slow --export-release slow "$(path "$ROOT/slowout/$O")" > out/slow.txt 2>&1; errs out/slow.txt; ls -la slowout; [ -f slowout/$O ] || { r 855 ERROR "$RUNNER_OS: the test game was not exported"; exit; }
echo '{"version":1,"decided":true,"crashes":"accepted","errors":"accepted","performance":"accepted","usage":"declined"}' > consent.json; export BLAZIUM_TELEMETRY_CONSENT_PATH=$(path "$ROOT/consent.json")
bad=; dead=; n=0; for i in 0 1 2 3 1 2 3; do n=$((n+1)); H=$ROOT/slowhome/$n; mkdir -p "$H"; W=0; [ $i = 3 ] && W=1; h=$(path "$H")
  HOME=$H XDG_DATA_HOME=$H APPDATA=$h LOCALAPPDATA=$h SLOW=$i MODE=none timeout 90 slowout/$O --headless > out/s$n.txt 2>&1; c=$?; find "$H" -name '*.log' -exec cat {} + >> out/s$n.txt
  N=$(find "$H" -name '*.dmp' | wc -l | tr -d ' '); K=$(find "$H" -name '*.json' -exec grep -lE '"kind": *"hang"' {} + | wc -l | tr -d ' '); echo "slow frame $i: exit $c, freeze reports $N, of the kind freeze $K (expected $W)"
  grep -q "pending at the end" out/s$n.txt || { dead="$dead $i"; head -c 1500 out/s$n.txt; find "$H"; continue; }
  [ "$N $K" = "$W $W" ] || bad="$bad frame $i gave $N;"; done
[ -z "$dead" ] || r 855 ERROR "$RUNNER_OS: the test game did not run to its end with slow frame:$dead"
[ -z "$bad" ]; pf $? 855 "$RUNNER_OS: a slow start is not reported as a freeze, a slow third frame is" "$RUNNER_OS: wrong number of freeze reports, slow$bad expected is 1 for frame 3 and 0 for the others"
