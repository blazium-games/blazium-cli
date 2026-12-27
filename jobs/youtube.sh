# Ads of YouTube, with a stand-in for YouTube.
editor; cdn web_nothreads_release.zip; cp tpl/web_nothreads_release.zip /tmp/t.zip; cd t/youtube; import game; mkdir -p out/YouTube
timeout 300 "$X" --headless --path game --export-release YouTube "$PWD/out/YouTube/index.html" > ex.txt 2>&1; [ -s out/YouTube/index.html ] || { errs ex.txt; exit; }
browser; ONLY=youtube node play.mjs > play.txt 2>&1; c=$?; cut -c1-400 play.txt; n=$(grep -c '^RESULT youtube' play.txt); [ $n = 6 ] || exit
pf $c 1125 "YouTube: 6 of 6 games run with a stand-in: ads, rewards, no ads, refused ads" "YouTube: $(grep '^RESULT' play.txt | grep -vc ' ok$') of 6 fail. $(errs ex.txt 1) $(grep '^RESULT' play.txt | grep -v ' ok$' | head -1 | cut -c1-160)"
