# KEY is the Android version and the test: on or off (the setting capture_context), or memory (the system ends the game for too little memory).
API=${KEY%-*}; W=${KEY#*-}; T=565; [ $W = memory ] && { T=1175; export EMU_MEMORY=2048; }
cd t/androidids; A=$ROOT/idapks/${W/memory/on}.apk; [ -f "$A" ] || { r $T ERROR "Android $API: no test game"; exit; }
openssl req -x509 -newkey rsa:2048 -nodes -keyout k.pem -out c.pem -days 2 -subj /CN=api.blazium.online -addext "subjectAltName=DNS:api.blazium.online" 2> /dev/null; sudo sysctl -w net.ipv4.ip_unprivileged_port_start=443
emulator_start "system-images;android-$API;google_apis;x86_64" pixel_6 || { r $T ERROR "Android $API: the emulator did not start"; exit; }
adb root; sleep 5; timeout 60 adb wait-for-device; adb shell setenforce 0; adb shell settings put secure immersive_mode_confirmations confirmed; adb shell settings put global hide_error_dialogs 1
# The game reaches only the stand-in on this computer.
printf '127.0.0.1 localhost\n::1 ip6-localhost\n10.0.2.2 api.blazium.online\n' > hosts; adb push hosts /data/local/tmp/hosts; adb shell chmod 644 /data/local/tmp/hosts; adb shell mount -o bind /data/local/tmp/hosts /system/etc/hosts
for i in $(seq 30); do adb shell ping -c 1 -W 2 api.blazium.online 2>&1 | grep -q "PING.*10.0.2.2" && break; sleep 3; done; adb shell ping -c 1 -W 2 api.blazium.online | head -1 | grep -q 10.0.2.2 || { r $T ERROR "Android $API: the address is not the stand-in"; exit; }
adb install -r "$A"; CONTEXT=${W/memory/on} timeout 2700 python3 -u drive.py android $API $([ $W = memory ] && echo memory) > drive.txt 2>&1; c=$?; cut -c1-400 drive.txt; grep -qE '^RESULT [0-9]+ failures' drive.txt || { r $T ERROR "Android $API, $W: $(grep '^RESULT' drive.txt || tail -1 drive.txt)"; exit; }
if [ $W = memory ]; then pf $c $T "Android $API: a game that the system ends for too little memory is reported once, after a yes only" "Android $API, too little memory: $(grep '^FAIL' drive.txt | head -2 | cut -c1-140 | tr '\n' ';')"
else pf $c $T "Android $API, capture_context $W: a crash names the installation and the play session after a yes only" "Android $API, capture_context $W: $(grep '^FAIL' drive.txt | head -3 | cut -c1-90 | tr '\n' ';')"; fi
