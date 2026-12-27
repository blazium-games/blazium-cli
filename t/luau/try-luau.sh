#!/bin/bash
# Usage: try-luau.sh PROGRAM FOLDER_WITH_PACKS
for p in "$2"/*.pck; do
  n=$(basename "$p" .pck)
  rm -rf run; mkdir -p run/Contents/MacOS run/Contents/Resources; cp "$1" run/Contents/MacOS/game
  cp "$p" run/Contents/MacOS/game.pck; cp "$p" run/Contents/Resources/game.pck
  [ "$(uname)" = Darwin ] && codesign -s - -f run/Contents/MacOS/game 2>/dev/null
  run/Contents/MacOS/game --headless < <(yes c) > out.txt 2>&1 & P=$!
  ( sleep 25; kill -9 $P 2>/dev/null ) & W=$!
  wait $P; c=$?; kill $W 2>/dev/null
  echo "RESULT $(uname -sm) | $n | exit $c | started $(grep -c '^START' out.txt) | running $(grep -c RUNNING out.txt) | alive after it $(grep -c '^ALIVE' out.txt)"
  grep -v '^\s*$' out.txt | head -25 | sed 's/^/    /'
done
