# Crashes, freezes and slow starts of an exported game in the iOS simulator. KEY: play or background.
[ -f ioscrash.tgz ] || { r 855 FAIL "iOS ($KEY): not tested, there is no game with the crash library. See ioscrash"; exit; }
cd t/ioscrash; mkdir -p keep; tar -xzf "$ROOT/ioscrash.tgz"; xcodebuild -version
xcodebuild -project ioscrash/IosCrash.xcodeproj -scheme IosCrash -configuration Release -sdk iphonesimulator -arch arm64 -derivedDataPath dd CODE_SIGNING_ALLOWED=NO DEBUG_INFORMATION_FORMAT=dwarf-with-dsym build > keep/xcode.txt 2>&1 ||
  { grep -E 'error:|Undefined|", referenced|ld:' keep/xcode.txt | head -20 | cut -c1-300; r 855 FAIL "iOS: Xcode cannot build the exported game: $(grep -hE 'Undefined symbols|error:' keep/xcode.txt | head -2 | sed 's#/[^ ]*/##g' | tr '\n' ' ')"; exit; }
part() { bash "$1" $2 > keep/$3.log 2>&1; c=$?; cat keep/$3.log; grep -q '^== ' keep/$3.log || { r 855 ERROR "$4: the test did not run"; return; }; pf $c 855 "$4" "$4: $(grep 'WRONG\|MISSING' keep/$3.log | grep -v 'frame warm' | head -4 | tr '\n' ' ')"; }
[ "$KEY" = background ] && { part play.sh background background "iOS: going to the background and back gives no report, 6 times"; exit; }
part slow.sh "" slow "iOS: a slow start is not reported as a freeze, a slow third frame is"
part play.sh "" play "iOS: crash, abort and freeze give one report each, a no and a normal end give none"
