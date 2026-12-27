# Games for the Mac and Windows computers, exported with the Linux editor.
editor; mkdir -p games/luau games/angle games/mac games/consent; cd t/luau
for c in luau_cases/*.luau; do cp "$c" luau/case.luau; import luau; timeout 120 "$X" --headless --path luau --export-pack macOS "$ROOT/games/luau/$(basename "$c" .luau).pck" > exp.log 2>&1 || errs exp.log; done; cd ../..
import t/angle; "$X" --headless --path t/angle --export-pack Windows "$ROOT/games/angle/game.pck" > out/a.log 2>&1; errs out/a.log
cdn macos.zip && cp tpl/macos.zip /tmp/macos.zip; import t/mac/game; for k in release debug; do "$X" --headless --path t/mac/game --export-$k mac "$ROOT/games/mac/$k.zip" > out/m.log 2>&1; errs out/m.log; done
L=$(prog linux_release.x86_64.zip); cdn windows_release_x86_64.exe; sed -i "s#TEMPLATE_LINUX#$L#; s#TEMPLATE_WINDOWS#$ROOT/tpl/windows_release_x86_64.exe#" t/consent/game/export_presets.cfg; import t/consent/game
"$X" --headless --path t/consent/game --export-release Windows "$ROOT/games/consent/game.exe" > out/c.log 2>&1; errs out/c.log; "$X" --headless --path t/consent/game --export-release Linux "$ROOT/games/consent/game.x86_64" > out/c.log 2>&1; errs out/c.log
find games -type f | xargs ls -la
