# edges.sh APK NAME: window size without immersive mode, a picture, and five presses of Back
P=app.blazium.edges; adb install --no-incremental -r "$1" 2>&1 | tail -1; adb logcat -c; adb shell monkey -p $P -c android.intent.category.LAUNCHER 1 > /dev/null 2>&1
for i in $(seq 40); do adb logcat -d | grep -q 'EDGE ready' && break; sleep 2; done
adb logcat -d | grep -aoE 'EDGE .*|Fatal signal.*|FATAL EXCEPTION.*|dlopen failed.*' | sed "s/^/$2 /"
adb shell dumpsys window | grep -aoE 'type=(statusBars|navigationBars)[^}]*frame=\[[0-9,]+\]\[[0-9,]+\] visible=[a-z]+' | sort -u | head -4 | sed "s/^/$2 /"
adb exec-out screencap -p > "shots/$2-$KEY.png"; adb logcat -c
for i in 1 2 3 4 5; do adb shell input keyevent 4; sleep 3; done
adb logcat -d | grep -aoE 'EDGE .*' | sed "s/^/$2 back: /"; echo "$2 RESULT $(adb logcat -d | grep -ac 'EDGE goback') go-back notifications for 5 presses, running: $(adb shell pidof $P)"
adb shell am force-stop $P; adb uninstall $P > /dev/null
