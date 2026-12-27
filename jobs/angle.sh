P=windows_release_$KEY; mkdir -p run; cdn $P.exe && cp tpl/$P.exe run/game.exe && cp games/angle/game.pck run/ || exit; cd run
timeout 180 ./game.exe --rendering-method gl_compatibility --rendering-driver opengl3_angle --audio-driver Dummy --resolution 640x360 > log.txt 2>&1; echo "exit $?"; [ -s result.txt ] || { tail -20 log.txt; exit; }; cat result.txt; mkdir -p ../shots; cp shot.png ../shots/$KEY.png
R=$(tr -d '\r' < result.txt | tail -1); grep -q ANGLE result.txt || { r 948 ERROR "$KEY: the game did not use ANGLE: $R"; exit; }
grep -q 'ANGLE.*d39da9a2abc4' result.txt; pf $? 948 "$KEY: starts and draws with the new ANGLE 8118.1" "$KEY: starts, but still with the old ANGLE: $R"
