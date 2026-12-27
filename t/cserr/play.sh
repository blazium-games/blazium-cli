set -x
chmod +x got/*/bin/blazium* || true
ED=$PWD/got/editor-mono/bin/blazium.linuxbsd.editor.x86_64.mono
mkdir -p out
dotnet nuget add source $PWD/got/editor-mono/nupkgs -n trial
V=$(ls got/editor-mono/nupkgs | sed -n 's/^\(Godot\|Blazium\)\.NET\.Sdk\.\(.*\)\.nupkg/\1 \2/p' | head -1); echo "sdk: $V"
sed -i "s/Godot.NET.Sdk\/SDKVERSION/${V% *}.NET.Sdk\/${V#* }/" game/ScriptErrors.csproj; cat game/ScriptErrors.csproj
T=$PWD/got
preset() { cat <<P
[preset.$1]
name="$2"
platform="Linux"
runnable=true
export_filter="all_resources"
export_path=""
[preset.$1.options]
custom_template/debug="$T/debug/bin/blazium.linuxbsd.template_debug.x86_64.mono"
custom_template/release="$T/release/bin/blazium.linuxbsd.template_release.x86_64.mono"
binary_format/architecture="x86_64"
dotnet/include_scripts_content=false
dotnet/include_debug_symbols=$3
P
}
(preset 0 symbols true; preset 1 nosymbols false) > game/export_presets.cfg
( cd game && timeout 600 $ED --headless --import ) > out/import.log 2>&1
mkdir -p ex/debug ex/release ex/release-nosymbols
( cd game && timeout 900 $ED --headless --export-debug symbols ../ex/debug/game ) > out/export-debug.log 2>&1
( cd game && timeout 900 $ED --headless --export-release symbols ../ex/release/game ) > out/export-release.log 2>&1
( cd game && timeout 900 $ED --headless --export-release nosymbols ../ex/release-nosymbols/game ) > out/export-release-nosymbols.log 2>&1
head -60 out/export-debug.log | cut -c1-400; tail -20 out/export-debug.log; find ex -maxdepth 3 | head -60
mv game game-moved
bad=0
for n in debug release release-nosymbols noconsent; do
  d=$n; [ $n = noconsent ] && d=release && export NO_CONSENT=1
  rm -rf ~/.local/share/godot ~/.local/share/blazium ~/.local/share/Blazium
  python3 server.py out/$n.jsonl & S=$!
  sleep 1
  ( cd ex/$d && timeout 90 ./game --headless ) > out/$n.log 2>&1
  kill $S
  python3 check.py $n || { bad=1; tail -60 out/$n.log; }
done
exit $bad
