cd t/mac; mkdir -p keep; unz "$ROOT/games/mac/release.zip" rel; APP=$(ls -d rel/*.app | head -1); [ -n "$APP" ] || exit; codesign -s - -f --deep -o runtime "$APP"; B=$(ls "$APP"/Contents/MacOS/* | head -1)
MODE=none "$B" --headless > keep/pre.txt 2>&1 & p=$!; ( sleep 60; kill -9 $p 2>/dev/null ) & wait $p; head -20 keep/pre.txt | cut -c1-250
grep -q '^breakpad true' keep/pre.txt || { grep -qE 'breakpad false|rror' keep/pre.txt && r 854 FAIL "$KEY: no crash reports on macOS: $(grep -E 'breakpad|SCRIPT ERROR|Failed to retrieve' keep/pre.txt | head -1)" || r 854 ERROR "$KEY: the game did not start"; exit; }
bash play.sh > play.txt 2>&1; c=$?; cut -c1-250 play.txt | tail -120; grep -q '^bad=' play.txt || { r 854 ERROR "$KEY: the test did not end"; exit; }
pf $c 854 "$KEY: crashes, freezes, consent, sending and the sandbox, $(grep -c ': code=' play.txt) starts. The app is signed only for this test" "$KEY: $(grep '^FAIL' play.txt | head -3 | tr '\n' ',')"
