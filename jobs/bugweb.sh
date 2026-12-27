# A bug report from a browser game, with a stand-in for the page. It makes no ticket.
editor; cdn web_nothreads_release.zip; sed -i "s#TEMPLATE#$ROOT/tpl/web_nothreads_release.zip#" t/bugweb/export_presets.cfg; cd t/bugweb; import .; mkdir -p out; "$X" --headless --path . --export-release Web "$PWD/out/index.html" > ex.txt 2>&1; [ -s out/index.html ] || { errs ex.txt; exit; }
browser; timeout 240 node play.mjs > play.txt 2>&1; cut -c1-400 play.txt; grep '^VERDICT' play.txt | while read -r _ s t; do r 218 $s "browser: $t"; done
