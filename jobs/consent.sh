cd t/consent; P=python3; if [ "$RUNNER_OS" = Windows ]; then P=python; G=$ROOT/games/consent/game.exe; D=d3d12; else sudo apt-get update -q > /dev/null; sudo apt-get install -yq mesa-vulkan-drivers xvfb libgl1-mesa-dri > /dev/null 2>&1; G=$ROOT/games/consent/game.x86_64; chmod +x "$G"; D="opengl3 vulkan"; fi
[ -f "$G" ] || exit; if [ "$RUNNER_OS" = Windows ]; then $P play.py "$G" yes yes $D > play.txt 2>&1; else xvfb-run -a -s "-screen 0 1600x1000x24" $P play.py "$G" yes yes $D > play.txt 2>&1; fi; cut -c1-500 play.txt
[ $(grep -c '^  PASS' play.txt) -gt 5 ] || exit
t() { a=$(grep -E '^  (PASS|FAIL)' play.txt | grep -cE "$2"); f=$(grep '^  FAIL' play.txt | grep -E "$2" | sort -u | head -2 | cut -c8-160 | tr '\n' ' '); n=$(grep '^  FAIL' play.txt | grep -cE "$2"); [ $a = 0 ] && return; pf $n $1 "$RUNNER_OS, $3: $a checks" "$RUNNER_OS, $3: $n of $a checks fail: $f"; }
t 210 'driver version|performance data arrived' "driver version and performance data"
t 571 'signs of life|sessions_agreed|ending: ' "play sessions with sign of life and ending"
t 565 'belong to one session|arrived twice| once: | once after|both marks from' "one session ID for all events of a run"
t 565 'nothing arrived|no event waits|no usage event' "nothing is sent without a yes"
t 565 'performance data (names|has a number)' "performance data carries the play session only after a yes in the engine's window"
