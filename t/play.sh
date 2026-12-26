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
check() { cat "$(data)"/Documents/logs/blazium.log >> keep/$1.txt; D=$(ls "$(dir)"/*.dmp 2>/dev/null | wc -l | tr -d ' '); N=$(grep -c POST keep/server.txt); G=$((N-SENT)); SENT=$N; R=ok; [ "$D" = "$2" ] && [ "$G" = "$3" ] && grep -q "game started" keep/$1.txt || { R=WRONG; FAIL=1; }
  echo "== $R $1: dumps $D (expected $2), sent $G (expected $3)"; grep -i "breakpad\|dump created\|asked\|sent \|pending\|error" keep/$1.txt | head -9; }
go() { start $1 "$2" $3; ( sleep 60; xcrun simctl terminate $DEV $ID; kill $P ) 2>/dev/null & K=$!; disown $K; wait $P; kill $K 2>/dev/null; check $3 $4 $5; }
show() { for f in "$(dir)"/*.dmp; do [ -f "$f" ] || continue; n=$1-$(basename "$f"); cp "$f" keep/$n; cp "${f%.dmp}.json" keep/$n.json; ./minidump-stackwalk --symbols-path syms "$f" > keep/$n.txt 2>/dev/null; grep -E "^Crash|^OS|^CPU|^ *[0-9]+  " keep/$n.txt | head -12; head -c 1500 "${f%.dmp}.json"; echo
  python3 - "${f%.dmp}.json" $2 <<'P' || FAIL=1
import json,sys
m=json.load(open(sys.argv[1])); d=m.get("metadata",{}); t=json.dumps(m)
bad=[] if d.get("kind")==sys.argv[2] else ["kind "+str(d.get("kind"))]
bad+=[w for w in ("before the crash","three","main.tscn") if w not in t]
print("details", "ok" if not bad else "MISSING "+str(bad)); sys.exit(bool(bad))
P
  done; }
go crash declined refused 0 0; go crash "" unset 0 0
go crash accepted crash 1 0; show crash crash; go none accepted crash-next 0 1; go none accepted crash-again 0 0
for m in abort thread; do rm -f "$(dir)"/*; go $m accepted $m 1 0; show $m crash; go none accepted $m-next 0 1; done
rm -f "$(dir)"/*; go hang accepted hang 1 0; show hang hang; go none accepted hang-next 0 1
rm -f "$(dir)"/*; start stay accepted closed; sleep 15; xcrun simctl terminate $DEV $ID; wait $P; check closed 0 0
start background accepted background; sleep 12; xcrun simctl launch $DEV com.apple.Preferences; sleep 15; xcrun simctl launch $DEV $ID; sleep 10; check background 0 0; xcrun simctl terminate $DEV $ID
xattr "$(dir)"; xattr "$(dir)" | grep -qi backup || { echo "WRONG the folder is in the backup"; FAIL=1; }
rm -f "$(dir)"/*; go crash accepted crash2 1 0; go none declined refuse-later 0 0
grep -q CrashData "$APP/PrivacyInfo.xcprivacy" || { echo "WRONG no crash data in the manifest"; FAIL=1; }
cat keep/server.txt; kill $SRV; xcrun simctl shutdown $DEV
exit $FAIL
