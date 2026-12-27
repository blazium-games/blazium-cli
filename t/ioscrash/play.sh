#!/bin/bash
# Runs the exported game on a simulator and shows what each ending leaves behind.
ID=games.blazium.ioscrash; mkdir -p keep syms
curl -fsSL https://github.com/rust-minidump/rust-minidump/releases/download/v0.27.0/minidump-stackwalk-aarch64-apple-darwin.tar.xz | tar -xJ --strip-components 1
curl -fsSL https://github.com/mozilla/dump_syms/releases/latest/download/dump_syms-aarch64-apple-darwin.tar.xz | tar -xJ --strip-components 1
DSYM=$(find dd -name "*.app.dSYM" | head -1); ./dump_syms --store syms "$DSYM"/Contents/Resources/DWARF/*; find syms -type f
APP=$(find dd -name "*.app" -type d | head -1); ls -la "$APP"; cat "$APP/PrivacyInfo.xcprivacy" | grep -A12 "CrashData\|PerformanceData"
DEV=$(xcrun simctl list devices available -j | python3 -c "import json,sys; d=json.load(sys.stdin)['devices']; print([x['udid'] for k,v in sorted(d.items()) if 'iOS' in k for x in v if 'iPhone' in x['name']][-1])")
xcrun simctl boot $DEV; xcrun simctl bootstatus $DEV | tail -1; xcrun simctl install $DEV "$APP"
python3 server.py keep > keep/server.txt 2>&1 & SRV=$!
FAIL=0; SENT=0
data() { xcrun simctl get_app_container $DEV $ID data; }
dir() { echo "$(data)/Documents/crashes"; }
# A yes has to be saved. The environment variable of the engine can only refuse.
start() { C="$(data)/Documents/telemetry_consent.json"; mkdir -p "$(dirname "$C")"; if [ -n "$2" ]; then echo "{\"version\":1,\"decided\":true,\"crashes\":\"$2\",\"errors\":\"$2\",\"performance\":\"$2\",\"usage\":\"declined\"}" > "$C"; else rm -f "$C"; fi
  rm -f "$(data)"/Documents/logs/*; SIMCTL_CHILD_MODE=$1 xcrun simctl launch --console-pty $DEV $ID > keep/$3.txt 2>&1 & P=$!; }
# name, expected dumps on the device, expected reports sent in this run
check() { cat "$(data)"/Documents/logs/blazium.log >> keep/$1.txt; D=$(ls "$(dir)"/*.dmp 2>/dev/null | wc -l | tr -d ' '); N=$(grep -c POST keep/server.txt); G=$((N-SENT)); SENT=$N; R=ok; F=0; case $1 in stop-*-next) F=$(grep -c "asked about freeze" keep/$1.txt); [ $F = 0 ] || echo "$1: the slow start was also reported as a freeze, $F";; esac; [ "$D" = "$2" ] && [ "$G" = "$(($3+F))" ] && { [ -n "$OLD" ] || grep -q "game started" keep/$1.txt && grep -q "available true singleton true upload mode 1" keep/$1.txt; } || { R=WRONG; FAIL=1; }
  echo "== $R $1: dumps $D (expected $2), sent $G (expected $3)"; grep -i "breakpad\|dump created\|asked\|sent \|pending\|error" keep/$1.txt | head -9; }
go() { start $1 "$2" $3; ( for i in $(seq 60); do sleep 1; grep -qs "pending at the end" "$(data)"/Documents/logs/blazium.log && { sleep 2; break; }; done; xcrun simctl terminate $DEV $ID; kill $P ) 2>/dev/null & K=$!; disown $K; wait $P; kill $K 2>/dev/null; check $3 $4 $5; }
show() { for f in "$(dir)"/*.dmp; do [ -f "$f" ] || continue; n=$1-$(basename "$f"); cp "$f" keep/$n; cp "${f%.dmp}.json" keep/$n.json; ./minidump-stackwalk --symbols-path syms "$f" > keep/$n.txt 2>/dev/null; grep -E "^Crash|^OS|^CPU|^ *[0-9]+  " keep/$n.txt | head -12; head -c 1500 "${f%.dmp}.json"; echo
  python3 - "${f%.dmp}.json" $2 <<'P' || FAIL=1
import json,sys
m=json.load(open(sys.argv[1])); d=m.get("metadata",{}); t=json.dumps(m)
bad=[] if d.get("kind")==sys.argv[2] else ["kind "+str(d.get("kind"))]
bad+=[w for w in ("before the crash","three",'"scene": "Main"') if w not in t]
print("details", "ok" if not bad else "MISSING "+str(bad)); sys.exit(bool(bad))
P
  done; }
count() { A=0; B=0; for f in "$(dir)"/*.dmp; do [ -f "$f" ] || continue; cp "$f" keep/$1-$(basename "$f"); if [ "$(head -c 4 "$f")" = MDMP ] && [ -s "${f%.dmp}.json" ]; then A=$((A+1)); else B=$((B+1)); fi; done; echo "$1: finished $A, unfinished $B"; }
timer() { ( sleep 45; xcrun simctl terminate $DEV $ID; kill $P ) 2>/dev/null & K=$!; disown $K; wait $P; kill $K 2>/dev/null; }
# iOS ends games all the time, so it never tells of a run without a normal end. And each report has the last line of the log.
finish() { grep "^log" keep/server.txt | sort | uniq -c; ls "$(dir)"; [ ! -e "$(dir)/runs" ] || { echo "WRONG there is a file about a run"; FAIL=1; }
  if grep -q "POST.*errors\|WITHOUT" keep/server.txt; then echo "WRONG see the server"; FAIL=1; fi; }
# The first start on a new simulator is slow.
go none "" warm-up 0 0
[ "$1" = background ] || for i in 1 2 3 4 5; do rm -f "$(dir)"/*; start thread accepted stop-$i; python3 stop.py "$(dir)" keep/stop-$i.txt; timer; count stop-$i; [ "$A $B" = "1 0" ] || { echo "WRONG stop-$i"; FAIL=1; }; go none accepted stop-$i-next 0 1; done
if [ "$1" = background ]; then for i in 1 2 3 4 5 6; do rm -f "$(dir)"/*; start background accepted bg-$i; sleep 12; xcrun simctl launch $DEV com.apple.Preferences; sleep 15; xcrun simctl launch $DEV $ID; sleep 10; check bg-$i 0 0; show bg-$i hang; xcrun simctl terminate $DEV $ID; wait $P; sleep 2; done; cat keep/server.txt; finish; exit $FAIL; fi
[ "$1" = stop ] && { cat keep/server.txt; exit $FAIL; }
go crash declined refused 0 0; go crash "" unset 0 0
go crash accepted crash 1 0; show crash crash; go none accepted crash-next 0 1; go none accepted crash-again 0 0
for m in abort thread; do rm -f "$(dir)"/*; go $m accepted $m 1 0; show $m crash; go none accepted $m-next 0 1; done
# The machine is slow while the report is written.
rm -f "$(dir)"/*; L=""; for i in $(seq 12); do yes > /dev/null & L="$L $!"; done; for i in 1 2 3 4; do (while :; do find /Applications -type f -size +200k -exec cat {} + > /dev/null; done) & L="$L $!"; done
date; start thread accepted thread-slow; timer; F=$(grep -c "asked about freeze" "$(data)"/Documents/logs/blazium.log); check thread-slow 1 $F; date; kill $L; pkill -f "find /Applications"; pkill -x cat; sleep 5; show thread-slow crash; go none accepted thread-slow-next 0 1
# A crash while a freeze report is written: only finished reports are sent.
for at in 5000 5150 5300 5600; do rm -f "$(dir)"/*; export SIMCTL_CHILD_AT=$at; start race accepted race-$at; timer; count race-$at; [ $A -ge 1 ] || { echo "WRONG no finished report"; FAIL=1; }
  go none accepted race-$at-next $B $A; done
rm -f "$(dir)"/*; go hang accepted hang 1 0; show hang hang; go none accepted hang-next 0 1
rm -f "$(dir)"/*; start stay accepted closed; sleep 15; xcrun simctl terminate $DEV $ID; wait $P; check closed 0 0
start background accepted background; sleep 12; xcrun simctl launch $DEV com.apple.Preferences; sleep 15; xcrun simctl launch $DEV $ID; sleep 10; check background 0 0; show background hang; xcrun simctl terminate $DEV $ID
xattr "$(dir)"; xattr "$(dir)" | grep -qi backup || { echo "WRONG the folder is in the backup"; FAIL=1; }
rm -f "$(dir)"/*; go crash accepted crash2 1 0; go none declined refuse-later 0 0; go crash accepted crash3 1 0
grep -q CrashData "$APP/PrivacyInfo.xcprivacy" || { echo "WRONG no crash data in the manifest"; FAIL=1; }
sleep 55; go none accepted much-later 0 1; cat keep/server.txt; finish; kill $SRV; xcrun simctl shutdown $DEV
exit $FAIL
