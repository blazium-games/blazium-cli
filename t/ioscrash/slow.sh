#!/bin/bash
# A game that loads for 8 seconds in one of its first frames. Only a slow third frame is a freeze.
ID=games.blazium.ioscrash; mkdir -p keep/slow; FAIL=0; APP=$(find dd -name "*.app" -type d | head -1)
DEV=$(xcrun simctl list devices available -j | python3 -c "import json,sys; d=json.load(sys.stdin)['devices']; print([x['udid'] for k,v in sorted(d.items()) if 'iOS' in k for x in v if 'iPhone' in x['name']][-1])")
xcrun simctl boot $DEV; xcrun simctl bootstatus $DEV | tail -1; xcrun simctl install $DEV "$APP"
D=$(xcrun simctl get_app_container $DEV $ID data)/Documents; mkdir -p "$D"
for i in warm 0 1 2 3 1 2 3; do
  case $i in 3) W=1;; *) W=0;; esac
  rm -rf "$D"/crashes/* "$D"/logs/*; echo '{"version":1,"decided":true,"crashes":"accepted","errors":"accepted","performance":"accepted","usage":"declined"}' > "$D/telemetry_consent.json"
  SIMCTL_CHILD_SLOW=${i/warm/0} SIMCTL_CHILD_MODE=none xcrun simctl launch --console-pty $DEV $ID > keep/slow/$i.txt 2>&1 & P=$!
  for s in $(seq 50); do sleep 1; grep -qs "pending at the end" "$D"/logs/blazium.log && break; done; xcrun simctl terminate $DEV $ID 2>/dev/null; kill $P 2>/dev/null; wait $P
  N=$(ls "$D"/crashes/*.dmp 2>/dev/null | wc -l | tr -d ' '); R=ok; grep -q "pending at the end" "$D"/logs/blazium.log && [ $N = $W ] || R=WRONG
  [ $i = warm ] || [ $R = ok ] || FAIL=1
  echo "== $R slow frame $i: freeze reports $N (expected $W)"; grep -h "is slow" "$D"/logs/blazium.log; grep -h '"kind"\|"frames"' "$D"/crashes/*.json 2>/dev/null
done
rm -rf "$D"/crashes/* "$D/telemetry_consent.json"; exit $FAIL
