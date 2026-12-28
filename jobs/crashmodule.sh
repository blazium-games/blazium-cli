# The check of the crash module's own repository, with a stand-in on this computer: crashes, freezes, consent, window, a run without a normal end.
editor; M=https://github.com/blazium-games; git clone -q --depth 1 --branch ended-runs-wait $M/crash_reporter_module_tests m || git clone -q --depth 1 $M/crash_reporter_module_tests m; git clone -q --depth 1 --branch "$(gh api repos/blazium-games/games_plugin/releases/latest --jq .tag_name)" $M/games_plugin addon
H=/etc/hosts; [ "$RUNNER_OS" = Windows ] && H=/c/Windows/System32/drivers/etc/hosts; for n in api.blazium.online uploader.blazium.online api.blazium.games blazium.games; do if [ "$RUNNER_OS" = Windows ]; then echo "127.0.0.1 $n" >> $H; else echo "127.0.0.1 $n" | sudo tee -a $H > /dev/null; fi; done
python -c 'import socket; assert {socket.gethostbyname(n) for n in ("api.blazium.online", "uploader.blazium.online")} == {"127.0.0.1"}' || { r 214 ERROR "$RUNNER_OS: the live service was not blocked"; exit; }
if [ "$RUNNER_OS" = Windows ]; then for k in release debug; do cdn windows_${k}_x86_64.exe; done; E=$(cygpath -m "$X"); T=$(cygpath -m "$ROOT/tpl/windows_release_x86_64.exe"); D=$(cygpath -m "$ROOT/tpl/windows_debug_x86_64.exe")
else E=$X; T=$(prog linux_release.x86_64.zip); D=$(prog linux_debug.x86_64.zip); sudo apt-get update -qq; sudo apt-get install -y -qq xvfb openbox > /dev/null; (Xvfb :99 -screen 0 1280x720x24 > /dev/null 2>&1 &); sleep 2; export DISPLAY=:99; (openbox > /dev/null 2>&1 &); fi
PYTHONIOENCODING=utf-8 timeout 1500 python m/release_check/check.py --editor "$E" --template "$T" --debug-template "$D" --addon addon/addons/blazium_games --results crash.json > out/crash.txt 2>&1; grep -aE '^(right|wrong|known)|checks are right|does not tell|rror' out/crash.txt | cut -c1-300; [ -f crash.json ] || { tail -20 out/crash.txt; r 214 ERROR "$RUNNER_OS: the test did not end"; exit; }
python - > verdict.txt <<'P'
import json
c = json.load(open("crash.json"))["checks"]
def say(t, rows, good, none):
    bad = [f"{r['case']}: {r['what']}" for r in rows if r["result"] == "wrong"]
    print(f"{t}|{'PASS' if rows and not bad else 'FAIL'}|" + (none if not rows else "; ".join(bad[:3]) if bad else good.format(n=len(rows))))
own = lambda r: r["case"] in ("ended", "addon")
say(214, [r for r in c if own(r)], "a run without a normal end is told once, after a yes only, {n} checks", "the engine does not tell of a run without a normal end")
say(566, [r for r in c if not own(r)], "crashes, freezes, consent and the crash window, {n} checks", "no checks")
P
tr -d '\r' < verdict.txt | while IFS='|' read -r t s x; do r $t $s "$RUNNER_OS: $x"; done
