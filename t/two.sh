#!/bin/bash
# Six threads abort at the same moment. Counts reports that were not finished.
for s in 0 8; do n=300; [ $s = 0 ] || n=25; export SLOW=$s; bad=0; other=0
for i in $(seq $n); do d=$PWD/two/$s-$i; mkdir -p "$d"; ( ./probe "$d" twoabort > "$d/log.txt" 2>&1 ) 2>/dev/null; c=$?; [ $c = 134 ] || other=$((other+1))
f=$(ls "$d"/*.dmp 2>/dev/null | head -1); { [ -n "$f" ] && [ "$(head -c 4 "$f")" = MDMP ] && ls "$d"/*.json >/dev/null 2>&1; } || bad=$((bad+1)); rm -rf "$d"; done
echo "RESULT hold=$s runs=$n lost=$bad other_exit=$other"; done
