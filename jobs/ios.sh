# What is in the public iOS templates, and the Xcode project for the Mac.
NM=$(ls /usr/bin/llvm-nm-* | sort -V | tail -1); AR=$(ls /usr/bin/llvm-ar-* | sort -V | tail -1); OD=$(ls /usr/bin/llvm-objdump-* | sort -V | tail -1); LIPO=$(ls /usr/bin/llvm-lipo-* | sort -V | tail -1)
for k in ios ios.mono; do cdn $k.zip || continue; rm -rf x; unz tpl/$k.zip x; noarm=; nocam=; nocs=
  for c in release debug; do for a in ios-arm64 ios-arm64_x86_64-simulator; do L=$(find x -path "*libgodot.ios.$c.xcframework/$a/libgodot.a" | head -1); [ -n "$L" ] || { echo "$k $c $a: no library"; noarm="$noarm $c"; continue; }
    w=$($LIPO -archs "$L" 2>/dev/null || $OD -a -f "$L" 2>/dev/null | grep -oE 'mach-o[^ ]*|architecture: \w+' | sort -u | tr '\n' ' '); n=$($NM -C "$L" 2>/dev/null | grep -c CSharpLanguage); echo "$k $c $a: architectures $w, CSharpLanguage $n"
    case $a in *simulator) case "$w" in *arm64*|*aarch64*) ;; *) noarm="$noarm $c";; esac;; esac; [ $n -gt 0 ] || nocs="$nocs $c/$a"; done; done
  find x -path '*libgodot_camera.ios*' -type f | sort | tee cam.txt; grep '\.a$' cam.txt > c2; mv c2 cam.txt; for c in release debug; do for a in ios-arm64/ ios-arm64_x86_64-simulator/; do grep -q "camera.*$c.*$a\|camera.*$a" cam.txt || nocam="$nocam $c/$a"; done; done
  [ -z "$noarm" ]; pf $? 1038 "$k.zip: the simulator library has arm64" "$k.zip: no arm64 in the simulator library:$noarm"
  [ -z "$nocam" ]; pf $? 1054 "$k.zip: the four camera libraries are there" "$k.zip: no camera library:$nocam"
  [ $k = ios.mono ] && { [ -z "$nocs" ]; pf $? 1052 "$k.zip: the C# support is in every library. An export from a Mac is not checked" "$k.zip: no C# support in:$nocs"; }; done; rm -rf x
editor; sed "s#TEMPLATE#$ROOT/tpl/ios.zip#" -i t/ios/export_presets.cfg; mkdir -p games/cam games/plain; import t/ios
"$X" --headless --path t/ios --export-release iOS "$ROOT/games/cam/Sim.ipa" > out/cam.txt 2>&1; errs out/cam.txt; sed -i 's#^modules/camera=true#modules/camera=false#' t/ios/export_presets.cfg
"$X" --headless --path t/ios --export-debug iOS "$ROOT/games/plain/Sim.ipa" > out/plain.txt 2>&1; errs out/plain.txt; ls games/*; tar -czf ios-games.tgz games
