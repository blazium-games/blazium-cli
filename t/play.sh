#!/bin/bash
A=x86_64; X=x86_64; [ "$(uname -m)" = arm64 ] && { A=aarch64; X=arm64; }
mkdir -p sw ds syms keep rel dbg
curl -fsSL https://github.com/rust-minidump/rust-minidump/releases/download/v0.27.0/minidump-stackwalk-$A-apple-darwin.tar.xz | tar -xJ -C sw --strip-components 1
curl -fsSL https://github.com/mozilla/dump_syms/releases/latest/download/dump_syms-$A-apple-darwin.tar.xz | tar -xJ -C ds --strip-components 1
D=$(ls -d tpl/*template_release.$X.dSYM); ./ds/dump_syms --store syms $D/Contents/Resources/DWARF/* 
# like the server: the symbol file is found by its ID, under the name that the report gives
for f in syms/*/*/*.sym; do i=$(basename "$(dirname "$f")"); mkdir -p "syms/MacCrash/$i"; mv "$f" "syms/MacCrash/$i/MacCrash.sym"; done; find syms -type f
unzip -q game-out/rel.zip -d rel; [ $X = arm64 ] && unzip -q game-out/dbg.zip -d dbg
python3 server.py keep > keep/server.txt 2>&1 & SRV=$!
w=0; until nc -z 127.0.0.1 8099; do sleep 1; w=$((w+1)); [ $w -lt 120 ] || exit 9; done; echo "test server ready after $w s"
APP=$(ls -d rel/*.app); DBG=$(ls -d dbg/*.app 2>/dev/null)
cat > ent.plist <<'P'
<?xml version="1.0" encoding="UTF-8"?><!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd"><plist version="1.0"><dict><key>com.apple.security.app-sandbox</key><true/><key>com.apple.security.network.client</key><true/></dict></plist>
P
codesign -dv "$APP" 2>&1 | grep -i "flags\|Signature"
codesign -s - -f --deep -o runtime "$APP" && codesign -dv "$APP" 2>&1 | grep -i flags
bad=0
fail() { echo "FAIL $1"; bad=1; }
ups() { grep -c POST keep/server.txt; }
# app, mode, name, allowed exit codes, reports left, uploads during this start
go() {
  B=$(ls "$1"/Contents/MacOS/* | head -1); s=$(date +%s); u=$(ups)
  MODE=$2 "$B" --headless > keep/$3.txt 2>&1 & p=$!; ( sleep 60; kill -9 $p 2>/dev/null ) & k=$!
  wait $p; c=$?; kill $k 2>/dev/null; wait $k 2>/dev/null
  [ -n "$DIR" ] || DIR=$(sed -n 's/.* dir \(.*\) pending.*/\1/p' keep/$3.txt | head -1)
  n=$(ls "$DIR"/*.dmp 2>/dev/null | wc -l | tr -d ' '); j=$(ls "$DIR"/*.json 2>/dev/null | wc -l | tr -d ' '); u=$(( $(ups) - u ))
  echo "$3: code=$c secs=$(( $(date +%s)-s )) dmp=$n json=$j log=$(ls "$DIR"/*.log 2>/dev/null | wc -l | tr -d ' ') uploads=$u"
  [[ " $4 " == *" $c "* ]] || fail "$3 exit code $c, wanted $4"
  [ "$5" = any ] || [ "$n" = "$5" ] || fail "$3 reports $n, wanted $5"
  [ "$5" = any ] || [ "$j" = "$5" ] || fail "$3 details $j, wanted $5"
  [ "$6" = any ] || [ "$u" = "$6" ] || fail "$3 uploads $u, wanted $6"
  [ $(( $(date +%s)-s )) -lt 40 ] || fail "$3 took too long"; }
show() { for f in "$DIR"/*.dmp; do [ -f "$f" ] || continue; n=$1-$(basename "$f"); cp "$f" "keep/$n"; cp "${f%.dmp}.json" "keep/$n.json"; cp "${f%.dmp}.log" "keep/$n.log" 2>/dev/null; ./sw/minidump-stackwalk --symbols-path syms "$f" 2>/dev/null > keep/$1.stack; grep -E "^Crash|^OS|^CPU|^ *[0-9]+  " keep/$1.stack | head -10; [ -z "$2" ] || grep -q "$2" keep/$1.stack || fail "$1 stack without $2"; m=$(sed -n "/^Loaded modules/,/^Unloaded/p" keep/$1.stack | grep -c "^0x"); echo "$1 modules $m"; [ "$m" -ge 20 ] || fail "$1 lists only $m modules"; grep -q "^0x.*MacCrash.*(main)\|^0x.*MacCrash" keep/$1.stack || fail "$1 does not list the game"; ls -l "$f" | cut -c1-10; head -c 1800 "${f%.dmp}.json"; echo; done; }
SEGV="139 138"; TRAP="133 132 134"
part() { # app, name: a crash, then the start that sends it
  go "$1" "$2" "$2$3" "$4" 1 0; show "$2$3" "$5"; go "$1" none "$2$3-next" 0 0 1; }
# the unit tests on this Mac, with the same file that the game uses
git init -q ut; (cd ut; git remote add origin https://github.com/blazium-games/blazium; git sparse-checkout set tests/data; git fetch -q --depth 1 --filter=blob:none origin 54a24b7e5363ff5a205976b250a04c789e13b15b; git checkout -q FETCH_HEAD); unzip -q tpl/macos.zip -d ut; U=$(ls ut/*.app/Contents/MacOS/*release*); chmod +x "$U"; codesign -s - -f "$U" 2>/dev/null; (cd ut; "../$U" --headless --test --test-case="*Crash*" --test-case-exclude="*YAML*" > ../keep/unit.txt 2>&1) || fail "unit tests"; tail -5 keep/unit.txt; grep -q "SUCCESS" keep/unit.txt || fail "no unit test result"
# starts once so that the folder is known, then without an answer
go "$APP" none first 0 0 0; go "$APP" crash unset "$SEGV" 0 0
go "$APP" say-declined no 0 0 0; go "$APP" crash refused "$SEGV" 0 0
go "$APP" say-accepted yes 0 0 0; grep -q "saved answer accepted" keep/yes.txt || { fail "the game did not save the answer"; exit 1; }
part "$APP" crash "" "$SEGV" induce_crash; part "$APP" abort "" "$TRAP"; part "$APP" thread "" "$SEGV" induce_crash
go "$APP" hang hang 0 0 0
mkdir -p "$DIR"; printf 'MDMP cut' > "$DIR/0A0A0A0A-0000-4000-8000-000000000001.dmp"; go "$APP" none cut 0 any any; ls "$DIR"; rm -f "$DIR"/0A0A*
go "$APP" child child 0 1 0; grep -q "the game goes on" keep/child.txt || fail "child ended the game"; go "$APP" none child-next 0 0 1
go "$APP" dump dump 0 1 0; grep "^manual" keep/dump.txt; go "$APP" none dump-next 0 0 1
# a report without its header was never finished: not offered, not sent, deleted once it is old
C="$DIR/0B0B0B0B-0000-4000-8000-000000000001.dmp"; head -c 4096 /dev/zero > "$C"; go "$APP" none unfinished 0 any 0; [ -f "$C" ] || fail "fresh unfinished report is gone"
grep -q "pending 0" keep/unfinished.txt || fail "unfinished report was offered"; touch -t 202612250000 "$C"; go "$APP" none unfinished-old 0 0 0; [ -f "$C" ] && fail "old unfinished report stayed"
go "$APP" say-declined no2 0 any 0; go "$APP" none refused-later 0 0 0
if [ -n "$DBG" ]; then codesign -s - -f --deep -o runtime "$DBG"; go "$APP" say-accepted yes2 0 0 0; part "$DBG" crash -debug "134 $SEGV"; export SLOW=8; part "$DBG" crash -slow "134 $SEGV"; part "$DBG" crash-late -slow "134 $SEGV"; part "$DBG" abort -slow "$TRAP"; SLOW=12; part "$DBG" crash -slower "134 $SEGV"; unset SLOW; tail -30 keep/crash-debug.txt | cut -c1-120; fi
codesign -s - -f --deep -o runtime --entitlements ent.plist "$APP"; DIR=; go "$APP" say-accepted yes3 0 0 0; echo "$DIR"; case "$DIR" in *Containers*) ;; *) fail "not in the sandbox";; esac
part "$APP" crash -sandbox "$SEGV" induce_crash
cat keep/server.txt; kill $SRV; echo "bad=$bad"; exit $bad
