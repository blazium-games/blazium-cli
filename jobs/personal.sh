# The lines come twice: right at the start and 2 seconds later. A line from before the first frame reaches the log file only with the next line.
# A crash of an exported game whose log is full of made-up personal data.
editor; L=$(prog linux_release.x86_64.zip); cd t/mac; mkdir -p keep ex
python3 - "$L" <<'P'
import sys
open('game/export_presets.cfg','w').write(f'[preset.0]\nname="linux"\nplatform="Linux"\nrunnable=true\nexport_filter="all_resources"\nexport_path=""\n[preset.0.options]\ncustom_template/release="{sys.argv[1]}"\nbinary_format/architecture="x86_64"\n')
s=open('game/main.gd').read(); i=s.index('\tawait get_tree().create_timer(2.0)')
s=s[:i]+'\tprint("mail tess.miller@example.com ip 203.0.113.77 file /home/tessmiller/game/save.dat token=tess4242abcd4242abcd password=hunter2 end of line")\n'+s[i:]
k=s.index('\tmatch mode:'); s=s[:k]+'\tprint("mail tess.miller@example.com ip 203.0.113.77 file /home/tessmiller/game/save.dat token=tess4242abcd4242abcd password=hunter2 end of line 2")\n\tprint("player tessmiller on kiwilaptop started with --password hunter3 end of line 3")\n'+s[k:]
open('game/main.gd','w').write(s)
P
grep -q include_logs game/project.godot || sed -i 's/^crash_reporter\/enabled=true/crash_reporter\/enabled=true\ncrash_reporter\/include_logs=true/' game/project.godot; python3 server.py keep > keep/server.txt 2>&1 & S=$!; sleep 2
# plain: as most games are. flush: with application/run/flush_stdout_on_print, so that the log is there to look at.
for v in plain flush; do [ $v = flush ] && sed -i 's/^crash_reporter\/enabled=true/crash_reporter\/enabled=true\nrun\/flush_stdout_on_print=true/' game/project.godot
  rm -f ex/*; import game; "$X" --headless --path game --export-release linux "$PWD/ex/game" > ex.txt 2>&1; [ -f ex/game ] || { errs ex.txt; kill $S; exit; }
  echo "== $v"; for m in say-accepted crash none; do MODE=$m USER=tessmiller LOGNAME=tessmiller HOSTNAME=kiwilaptop timeout 60 ./ex/game --headless > keep/$v-$m.txt 2>&1; echo "$m exit $?"; [ $m = crash ] && find ~/.local/share -name '*.dmp' -o -name '*.log' | grep crashes | xargs ls -la; done
  mkdir -p $v; mv keep/up*.bin $v/ 2>/dev/null; done; kill $S; cat keep/server.txt; f=$(ls plain/*.bin 2>/dev/null | head -1); g=$(ls flush/*.bin 2>/dev/null | head -1)
[ -n "$f" ] || { echo "no report arrived"; exit; }; grep -aq 'end of line 2' "$f"; pf $? CrashLog "the log of a crash arrives with the last lines of the game" "the report of a crash has no log, or not the last lines, unless the game sets flush_stdout_on_print or the player said yes in the same run"
[ -n "$g" ] && grep -aq 'end of line' "$g" || { echo "the log is not in the report"; exit; }; grep -a 'end of line' "$g" | head -3; bad=
# the dump itself may hold everything, so only the text parts count
python3 - "$g" > parts.txt <<'P'
import re,sys
b=open(sys.argv[1],'rb').read(); m=re.match(rb'--[^\r\n]+',b); [print(p[:200000].decode('utf8','replace')) for p in b.split(m.group(0)) if b'MDMP' not in p]
P
for w in tess.miller@example.com 203.0.113.77 tessmiller tess4242abcd hunter2 kiwilaptop hunter3; do grep -q -- "$w" parts.txt && bad="$bad $w"; done; [ -z "$bad" ]; pf $? 585 "the log of a crash report has no email, IP address, home folder, key, password or name of the user or the computer. Tags and custom data are not checked" "still in the log of the crash report:$bad"
