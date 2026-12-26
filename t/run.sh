#!/bin/bash
# Runs every crash and checks how the process ended and what it left.
bad=0; arch=$(uname -m)
one() { # mode, wanted dumps, most seconds, allowed exit codes
  d=$PWD/out/$1; rm -rf "$d"; mkdir -p "$d"; s=$(date +%s)
  ( ./probe "$d" "$1" > "$d/log.txt" 2>&1 ) & p=$!
  ( sleep 60; pkill -9 -f "probe $d" ) & k=$!
  wait $p; code=$?; kill $k 2>/dev/null; wait $k 2>/dev/null; t=$(( $(date +%s) - s ))
  n=$(ls "$d"/*.dmp 2>/dev/null | wc -l | tr -d ' '); j=$(ls "$d"/*.json 2>/dev/null | wc -l | tr -d ' ')
  u=0; for f in "$d"/*.dmp; do [ -f "$f" ] && [ "$(head -c 4 "$f")" != MDMP ] && u=$((u+1)); done
  r=ok; [ $u = 0 ] || [ "$2" = any ] || r=BAD; [[ " $4 " == *" $code "* ]] && [ "$t" -le "$3" ] || r=BAD; [ "$2" = any ] || [ "$n" = "$2" ] || r=BAD; [ "$2" = any ] || [ "$j" = "$2" ] || r=BAD
  [ $r = ok ] || bad=1
  echo "$r $1 code=$code secs=$t dumps=$n json=$j unfinished=$u"
  [ $r = ok ] || tail -5 "$d/log.txt"
}
# A slow disk: the report is held in the middle.
export SLOW
slow() {
SLOW=8; one segv 1 12 "139 138"; one abort 1 12 134; one thread 1 12 "139 138"; one manual 1 12 0
for i in 1 2 3; do one lateabort 1 12 "139 138"; one lateabort2 1 12 134; one latesegv 1 12 "139 138"; one latesegv2 1 12 134; one latemanual 1 12 "139 138"; one twoabort 1 12 134; done
SLOW=12; one segv 1 16 "139 138"; one abort 1 16 134; one lateabort 1 16 "139 138"; one manualthencrash any 40 "139 138"
SLOW=30; one segv any 23 137; SLOW=0; }
if [ -n "$ONLY_SLOW" ]; then slow; echo "old code, only for comparison"; exit 0; fi
slow
one segv 1 5 "139 138"; one thread 1 5 "139 138"; one stack 1 5 "139 138"; one abort 1 5 134; one throw 1 5 134
one trap 1 5 "133 132"; one manual 1 5 0; one hang 20 20 0; one after 3 5 "139 138"; one off 0 5 "139 138"; one disabled 0 5 "139 138"
one raise 1 5 134; one outside 1 5 134; for i in $(seq 40); do one twoabort 1 5 134; done; one child 0 9 0; cat out/child/log.txt
one held any 24 "137 139 138"; one released any 24 "137 139 138"
STALL=1 one segv 0 23 137; mv out/segv out/stall; STALL=1 one abort 0 23 137; STALL=2 one segv 1 8 "139 138"; one segv 1 5 "139 138"; one abort 1 5 134
for m in busy busyabort; do slow=0; none=0; ended=0
 for i in $(seq 1 60); do one $m any 24 "139 138 134 137" > line.txt; grep -q ^ok line.txt && ended=$((ended+1)) || cat line.txt
  grep -q "dumps=0" line.txt && none=$((none+1)); [ "$(sed 's/.*secs=\([0-9]*\).*/\1/' line.txt)" -ge 4 ] && slow=$((slow+1)); done
 echo "$m: ended $ended of 60, no report $none, slower than 4 s $slow"; done
for m in segv thread stack abort throw trap manual after busy; do echo "== $m"; for f in out/$m/*.dmp; do ./sw/minidump-stackwalk --symbols-path syms "$f" 2>/dev/null | grep -E "^Crash|^OS|^CPU|^ *[0-9]+  |^Thread .*crash" | head -9; done; done
cat out/segv/*.json; ls -la out/segv
exit $bad
