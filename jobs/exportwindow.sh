# The export window with crash reports on. It may warn only about a template that has no crash reports.
editor; for f in android_release.apk android_debug.apk macos.zip ios.zip; do cdn $f && cp tpl/$f "$TD/"; done; sudo apt-get install -yq xvfb > /dev/null 2>&1
mkdir -p fake/lib/x86_64; head -c 3000000 /dev/urandom > fake/lib/x86_64/libgodot_android.so; (cd fake; zip -qr ../tpl/without.apk lib); sed -i "s#WITHOUT#$ROOT/tpl/without.apk#" t/exportwindow/export_presets.cfg; import t/exportwindow
timeout 300 xvfb-run -a "$X" --editor --path t/exportwindow --rendering-driver opengl3 > out/w.txt 2>&1; grep -a 'WINDOW\|SCRIPT ERROR' out/w.txt | cut -c1-900; grep -aq '^WINDOW end' out/w.txt || { tail -20 out/w.txt; exit; }
grep -aE '^WINDOW PRESET .* / OPTION .*[a-z]' out/w.txt > /dev/null || { r 855 ERROR "export window: no preset has a hint, not even the one without crash reports"; exit; }
# The hint has to fit the template. An old template for iOS has no crash reports, and there the hint is right.
has() { [ "$(unzip -p tpl/$1 "$2" 2> /dev/null | grep -ac application/crash_reporter/upload_mode)" -gt 0 ]; }
bad=; while read -r p f in; do l=$(grep -a "^WINDOW PRESET $p " out/w.txt); [ -n "$l" ] || { r 855 ERROR "export window: no preset $p"; continue; }; no=0; echo "$l" | grep -qE 'support analytics only|lacks crash reporting' && no=1
  has $f "$in" && there=1 || there=0; echo "$p: crash reports in the template $there, hint that there are none $no"; [ $((there + no)) = 1 ] || bad="$bad $p"
done <<< "Android android_release.apk *libgodot_android.so
macOS macos.zip *blazium_macos_release.*
iOS ios.zip *release.xcframework*/libgodot.a"
[ -z "$bad" ]; pf $? 855 "export window: says right for Android, macOS and iOS whether the template has crash reports" "export window: wrong about crash reports in the template for:$bad"
grep -a '^WINDOW PRESET AndroidWithout ' out/w.txt | grep -q 'release template lacks crash reporting'; pf $? 855 "export window: warns about a template without crash reports" "export window: does not name a template without crash reports"
