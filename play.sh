#!/bin/bash
# Runs in a network of its own, so nothing can reach the real service.
ip link set lo up; export HOME=/tmp/h XDG_DATA_HOME=/tmp/h/d LIBGL_ALWAYS_SOFTWARE=1; mkdir -p $XDG_DATA_HOME
printf '127.0.0.1 api.blazium.online localhost\n::1 api.blazium.online\n' > /tmp/hosts; mount --bind /tmp/hosts /etc/hosts
curl -sm 5 https://1.1.1.1 > /dev/null && { echo "the network is open, stop"; exit 1; }
openssl req -x509 -newkey rsa:2048 -nodes -keyout k.pem -out c.pem -days 2 -subj /CN=api.blazium.online -addext "subjectAltName=DNS:api.blazium.online" 2> /dev/null
python3 server.py & SRV=$!; Xvfb :7 -screen 0 1280x800x24 > /dev/null 2>&1 & X=$!; export DISPLAY=:7; sleep 3
D="$XDG_DATA_HOME/blazium/app_userdata/SessTest"
run() { echo "== $1"; touch got.jsonl; echo "{\"case\":\"$1\"}" >> got.jsonl; shift; env "$@" timeout ${KILL:+-s KILL} ${KILL:-220} ./g/out/game 2>&1 | grep -vE "^\s*$|OpenGL API" | head -40; }
rm -rf /tmp/h/d/*
run first-start SECONDS=1
D=$(dirname "$(find /tmp/h -name logs -type d | head -1)"); [ -d "$D" ] || D=$(find /tmp/h -type d -name SessTest | head -1); echo "data folder $D"
echo '{"version":1,"decided":true,"crashes":"accepted","errors":"accepted","performance":"declined","usage":"accepted"}' > "$D/telemetry_consent.json"
run old-yes SECONDS=70 CRASH=1
run old-yes-next SECONDS=35
run window-yes BUTTON=AcceptAllButton SECONDS=170 CRASH=1
run window-yes-next SECONDS=35
KILL=45 run killed SECONDS=100
run killed-next SECONDS=35
run window-no BUTTON=DeclineAllButton SECONDS=70 CRASH=1
run after-no SECONDS=35
cat "$D/telemetry_consent.json"; find "$D" -type f; kill $SRV $X
python3 check.py
