# A game that is closed while a server name is looked up. The test name server answers late or never.
editor; cd t/lookup; mkdir -p g; import game; "$X" --headless --path game --export-pack Pack ../g/game.pck > ex.txt 2>&1; [ -f g/game.pck ] || { errs ex.txt; exit; }
if [ "$RUNNER_OS" = Windows ]; then cdn windows_release_x86_64.exe; cp "$ROOT/tpl/windows_release_x86_64.exe" g/game.exe; python dns.py > dns.txt 2>&1 & sleep 3
  powershell -c 'Add-DnsClientNrptRule -Namespace ".slow.test" -NameServers "127.0.0.1"; Clear-DnsClientCache'; timeout 3000 python run.py g/game.exe new 50 > run.txt 2>&1; c=$?
else cp "$(prog linux_release.x86_64.zip)" g/game.x86_64; timeout 3000 bash linux.sh g/game.x86_64 new 50 > run.txt 2>&1; c=$?; fi
grep -aE '^RESULT|FAULT|normal|name server|rror' run.txt | cut -c1-250; grep -q '^RESULT new bad' run.txt || { tail -20 run.txt; exit; }
pf $c 976 "$RUNNER_OS: a game closes at once, also while a server name is looked up. Longest: $(grep -oE 'longest [0-9.]+' run.txt | cut -d' ' -f2 | sort -n | tail -1) s" "$RUNNER_OS: closing during a name lookup: $(grep -E '^RESULT new \|' run.txt | grep -vE 'faults 0, over 4 s 0' | cut -d'|' -f2 | head -2 | tr '\n' ';')"
