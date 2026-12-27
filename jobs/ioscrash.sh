# Is the crash library in the public iOS template, and an exported game for the Mac.
NM=$(ls /usr/bin/llvm-nm-* | sort -V | tail -1); cdn ios.zip || exit; unz tpl/ios.zip x
S=$(find x -path '*libgodot.ios.release.xcframework/ios-arm64_x86_64-simulator/libgodot.a'); D=$(find x -path '*libgodot.ios.release.xcframework/ios-arm64/libgodot.a')
T=$ROOT/tpl/ios.zip; if trial ioslib "$ROOT/tpl/lib.a"; then cp tpl/lib.a "$S"; (cd x; zip -qry1 ../tpl/ios-trial.zip .); T=$ROOT/tpl/ios-trial.zip; D=; fi # a test build has a library for the simulator only
bad=; for L in "$S" ${D:+"$D"}; do n=$($NM -C "$L" 2>/dev/null | grep -c 'google_breakpad::ExceptionHandler'); echo "$L: $n names of the crash library"; [ $n -gt 0 ] || bad="$bad $(basename "$(dirname "$L")")"; done
[ -z "$bad" ]; pf $? 855 "iOS template: the crash library is in it" "iOS template: no crash library in:$bad"; [ -z "$bad" ] || exit; rm -rf x
editor; G=t/ioscrash/game; mkdir -p games/ioscrash; sed -i "s#/tmp/ios.zip#$T#; s#^export_path=.*#export_path=\"\"#" $G/export_presets.cfg
sed -i 's#^run/flush_stdout_on_print=.*#run/flush_stdout_on_print=false#' $G/project.godot # as in most games
import $G; "$X" --headless --path $G --export-release ios "$ROOT/games/ioscrash/IosCrash.xcodeproj" > out/e.txt 2>&1; errs out/e.txt; ls games/ioscrash
[ -d games/ioscrash/IosCrash.xcodeproj ] && tar -czf ioscrash.tgz -C games ioscrash || r 855 ERROR "iOS: the test game was not exported"
