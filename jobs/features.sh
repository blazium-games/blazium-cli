# What does the exported game know about its platform? The pack is played by the public Linux program.
sed -i "s#ROOT#$ROOT#" t/features/export_presets.cfg
editor; cdn web_nothreads_release.zip; cdn blazium_host_release.zip; L=$(prog linux_release.x86_64.zip); import t/features
one() { # preset, word
  mkdir -p "out/$1"; f=index.html; case "$1" in WeChat|Douyin|TikTok) f=game.json;; esac
  timeout 300 "$X" --headless --path t/features --export-release "$1" "$ROOT/out/$1/$f" > out/$1.log 2>&1
  P=$(find out/$1 -type f \( -name '*.pck' -o -name '*pck*' \) | head -1); [ -n "$P" ] || P=$(grep -rlaE '^GDPC' out/$1 | head -1)
  [ -n "$P" ] || { echo "$1: no pack"; find out/$1 -type f | head -20 >&2; errs out/$1.log >&2; echo nopack; return; }
  rm -rf out/play; mkdir out/play; cp "$L" out/play/game; cp "$P" out/play/game.pck; timeout 60 out/play/game --headless > out/play.log 2>&1; grep "^FEATURE $2 " out/play.log || { echo "$1 $P" >&2; head -12 out/play.log >&2; echo "no answer"; }; }
one Control reddit > out/a.txt; cat out/a.txt; grep -q "FEATURE reddit true setting special" out/a.txt || { r 1108 ERROR "a game with the name written into Custom Features does not know it either: $(tail -1 out/a.txt)"; exit; }
bad=; good=
for w in Reddit:reddit Discord:discord YouTube:youtube Telegram:telegram WeChat:wechat WeChat:minigame Douyin:douyin Douyin:minigame TikTok:tiktok TikTok:minigame; do
  a=$(one ${w%:*} ${w#*:} | tail -1); echo "$w -> $a"; case "$a" in *" true setting "*) good="$good ${w#*:}";; *nopack) bad="$bad ${w%:*}(no pack)";; *) bad="$bad $w";; esac; done
[ -z "$bad" ] && r 1108 PASS "known in the game:$good" || r 1108 FAIL "not known in the game:$bad. Known:${good:- none}"
