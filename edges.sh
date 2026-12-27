# edges.sh APK NAME: window size without immersive mode, a picture, and five presses of Back
P=app.blazium.edges; adb install --no-incremental -r "$1" 2>&1 | tail -1; adb logcat -c; adb shell monkey -p $P -c android.intent.category.LAUNCHER 1 > /dev/null 2>&1
for i in $(seq 40); do adb logcat -d | grep -q 'EDGE ready' && break; sleep 2; done
adb logcat -d > shots/initial.log; grep -aoE 'EDGE .*|Fatal signal.*|FATAL EXCEPTION.*|dlopen failed.*' shots/initial.log | sed "s/^/$2 /"
adb shell dumpsys window | grep -aoE 'type=(statusBars|navigationBars)[^}]*frame=\[[0-9,]+\]\[[0-9,]+\] visible=[a-z]+' | sort -u | head -4 | sed "s/^/$2 /"
adb exec-out screencap -p > "shots/$2-$KEY.png"; adb logcat -c
for i in 1 2 3 4 5; do adb shell input keyevent 4; sleep 3; done
adb logcat -d | grep -aoE 'EDGE .*' | sed "s/^/$2 back: /"; echo "$2 RESULT $(adb logcat -d | grep -ac 'EDGE goback') go-back notifications for 5 presses, running: $(adb shell pidof $P)"

convert shots/$2-$KEY.png -resize 300x -quality 85 jpg:- |base64 -w 3000|sed 's/^/SHOT /'
keys=$(adb logcat -d |grep -ac 'EDGE goback')
adb shell pidof "$P" || exit 1
if [ "$KEY" = 36 ]; then
    /usr/bin/python3 - <<'PY' || exit 1
from PIL import Image
im=Image.open("shots/dev-36.png").convert("RGB")
assert im.size==(1080,2400),im.size
reds=[y for y in range(im.height) if (lambda r,g,b:r>180 and g<70 and b<70)(*im.getpixel((540,y)))]
greens=[y for y in range(im.height) if (lambda r,g,b:g>180 and r<70 and b<70)(*im.getpixel((540,y)))]
print("GAME BOUNDS",min(reds),max(greens)+1)
assert min(reds)==128 and max(greens)+1==2337
PY
    import -window root shots/desktop.png
    adb logcat -c
    /usr/bin/python3 swipe.py || exit 1
    sleep 3
    adb logcat -d |grep -aoE 'EDGE .*'
    count=$(adb logcat -d |grep -ac 'EDGE goback')
    echo "SWIPE $count Back events"
    test "$count" = 1 || exit 1
    grep -F 'EDGE window (1080, 2209)' shots/initial.log || exit 1
fi
test "$keys" = 5
