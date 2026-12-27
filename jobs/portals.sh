editor; cdn web_nothreads_release.zip; cp tpl/web_nothreads_release.zip /tmp/t.zip; cd t/portals
# Only the Discord game names the class Discord. The others must not fail because that class is missing.
sed 's/^var discord: Object = Discord$/var discord: Object = Engine.get_singleton("Discord") if Engine.has_singleton("Discord") else null/' game/main.gd | sed -E 's/\b(YouTube|Telegram|Meta|Newgrounds|GameDistribution)\./_p("\1")./g' > other.gd; printf '\n\nfunc _p(id: String) -> Object:\n\treturn Engine.get_singleton(id)\n' >> other.gd; sed -E 's/\b(YouTube|Telegram|Meta|Newgrounds|GameDistribution)\./_p("\1")./g' game/main.gd > discord.gd; printf '\n\nfunc _p(id: String) -> Object:\n\treturn Engine.get_singleton(id)\n' >> discord.gd;
for p in Discord YouTube Telegram Meta Newgrounds GameDistribution; do
  [ $p = Discord ] && cp discord.gd game/main.gd || cp other.gd game/main.gd; import game; mkdir -p out/$p
  timeout 300 "$X" --headless --path game --export-release $p "$PWD/out/$p/index.html" > $p.log 2>&1; [ -s out/$p/index.html ] && echo "EXPORT $p ok" || { echo "EXPORT $p FAILED"; errs $p.log; }; done
browser; node play.mjs > play.txt 2>&1; cut -c1-500 play.txt
for w in youtube:311 discord:315 telegram:316 meta:317 newgrounds:Newgrounds gamedistribution:GameDistribution; do n=${w%:*}
  a=$(grep -c "^RESULT $n" play.txt); b=$(grep "^RESULT $n" play.txt | grep -vc ' ok$'); [ $a = 0 ] && continue
  [ $b = 0 ] && r ${w#*:} PASS "$n: $a of $a games run with a stand-in for the platform" || r ${w#*:} FAIL "$n: $b of $a fail. $(grep "^RESULT $n" play.txt | grep -v ' ok$' | head -1 | cut -d' ' -f2-)"; done
