set -ux
chmod +x got/*/bin/blazium*
ED=$PWD/got/editor/bin/blazium.linuxbsd.editor.x86_64
cat > game/export_presets.cfg <<P
[preset.0]
name="linux"
platform="Linux"
runnable=true
export_filter="all_resources"
export_path=""
[preset.0.options]
custom_template/release="$PWD/got/release/bin/blazium.linuxbsd.template_release.x86_64"
binary_format/architecture="x86_64"
P
mkdir -p out ex
(cd game && timeout 600 $ED --headless --import) > out/import.log 2>&1
(cd game && timeout 120 $ED --headless) > out/editor-run.log 2>&1
(cd game && timeout 900 $ED --headless --export-release linux ../ex/game) > out/export.log 2>&1
mv game game-moved
(cd ex && timeout 90 ./game --headless) > out/exported.log 2>&1
for i in 1 2 3; do
  (cd ex && timeout 120 ./game --headless) > out/after-$i.log 2>&1
  for n in after; do echo "== $n $i"; grep SPEED out/$n-$i.log; done
done
bad=0
for n in editor-run exported; do
  echo "== $n"; grep -o 'RESULT.*' out/$n.log | LC_ALL=C sort -u | diff - want.txt && echo "$n is right" || { bad=1; tail -40 out/$n.log; }
done
exit $bad
