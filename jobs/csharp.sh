editor mono; E=$(dirname "$X"); N=$E/GodotSharp/Tools/nupkgs; ls "$N"; sudo apt-get install -yq xvfb > /dev/null 2>&1
python3 t/csfail/check_dotnet_export.py "$X" > out/fail.txt 2>&1; c=$?; grep -E '^(OK|WRONG)|Traceback|Error' out/fail.txt
if [ $(grep -cE '^(OK|WRONG)' out/fail.txt) = 6 ]; then
  if ! grep -q '^OK: Linux, C# builds' out/fail.txt; then sed -n 1,60p out/fail.txt | cut -c1-300; r 1067 ERROR "a C# project without a mistake does not export"
  else pf $c 1067 "an export with a broken C# project ends as failed on 5 platforms, a good one works" "ends as successful with a broken C# project: $(grep '^WRONG' out/fail.txt | sed 's/WRONG: //; s/, C#.*exit code/ exit/' | tr '\n' ',')"; fi; fi
timeout 900 python3 t/csfail/window.py "$X" t/csfail/win/addons t/csfail > out/window.txt 2>&1; cut -c1-300 out/window.txt | head -30
python3 - <<'P'
import re
t = open('out/window.txt', encoding='utf8', errors='replace').read(); p = t.split('==== window,')
res = [re.findall(r'WINDOW RESULT visible=(\w+) text=(.*)', x) for x in p[1:]]
if len(res) == 2 and 'WINDOW dialog' in t:
    ok = any(v == 'true' for v, _ in res[0])
    print('export window after a failed C# build:', res); open('results/csharp.txt', 'a').write(f"1067|{'PASS' if ok else 'FAIL'}|export window, button Export PCK/ZIP: {'shows that a broken C# project failed' if ok else 'shows nothing after a broken C# project'}\n")
P
# script errors
D=$(prog linux_debug.x86_64.mono.zip); R=$(prog linux_release.x86_64.mono.zip); cd t/cserr
sed -i "s#^ED=.*#ED=\"$X\"#; s#^T=.*##; s#^chmod .*##; s#^dotnet nuget.*#dotnet nuget add source \"$N\" -n trial#; s#ls got/editor-mono/nupkgs#ls \"$N\"#; s#\$T/debug/bin/blazium.linuxbsd.template_debug.x86_64.mono#$D#; s#\$T/release/bin/blazium.linuxbsd.template_release.x86_64.mono#$R#; s# \$ED --headless# \"\$ED\" --headless#g" play.sh
bash play.sh > play.txt 2>&1; c=$?; grep -vE '^\+' play.txt | grep -aE '^====|missing|gdscript|luau|csharp|\.cs:|nothing sent|sdk:|rror' | cut -c1-300 | head -60
for f in out/debug.log out/release.log out/export-release.log; do echo "---- $f"; grep -av '^$' $f | head -25 | cut -c1-300; done
S=$(ls out/*.jsonl 2>/dev/null | wc -l); [ -f ex/release/game ] || { echo "no exported game"; tail -40 play.txt | cut -c1-300; exit; }
if [ $c = 0 ]; then r 1034 PASS "Luau and C# errors arrive with file, line and stack, in debug and release. Nothing arrives without a yes"; else r 1034 FAIL "$(grep -a '^missing' play.txt | head -1)$([ $S = 0 ] && echo ' No error arrived at all')"; fi
H=$(cat out/debug.jsonl out/release.jsonl 2>/dev/null | grep -oE 'engine_hash[^,}]{0,60}' | head -1); [ -n "$H" ] && r 213 PASS "the engine sends its commit with script errors: $H" || r 213 FAIL "engine_hash is not sent with script errors ($S receivers got something)"
[ $c = 0 ] && r 213 PASS "Luau and C# errors are in the list" || r 213 FAIL "Luau and C# errors are missing, see 1034"
