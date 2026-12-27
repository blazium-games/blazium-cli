editor; android t/tv/game; cd t/tv; mkdir -p out
curl -fsSL -o /tmp/bt.jar https://github.com/google/bundletool/releases/download/1.18.1/bundletool-all-1.18.1.jar
gh release download -R blazium-games/blazium-cli -p blazium-cli-linux-x86_64 -D /tmp && chmod +x /tmp/blazium-cli-linux-x86_64
"$X" --headless --path game --install-android-build-template --export-release Tv ../out/tv.aab > out/tv.txt 2>&1; errs out/tv.txt
if [ -f out/tv.aab ]; then java -jar /tmp/bt.jar dump manifest --bundle out/tv.aab > out/tv.xml; grep -E 'uses-feature|banner' out/tv.xml | cut -c1-250; bad=
  for f in android.software.leanback android.hardware.touchscreen; do n=$(grep -c "uses-feature.*\"$f\"" out/tv.xml); [ $n = 1 ] || bad="$bad $f stands $n times."; done; grep -q 'android:banner=' out/tv.xml || bad="$bad No banner."
  [ -z "$bad" ]; pf $? 1051 "AAB has both TV lines once and the banner" "AAB:$bad"
  /tmp/blazium-cli-linux-x86_64 deploy check --for android-tv out/tv.aab > out/check.txt 2>&1; c=$?; cat out/check.txt; pf $c 1051 "blazium-cli deploy check --for android-tv reports nothing" "blazium-cli deploy check: $(sed -n '/"problems"/,/\]/p' out/check.txt | grep '"' | sed 1d | tr -s ' \n' ' ')"
else tail -15 out/tv.txt; fi
# the start on an Android TV emulator: 32 bit x86 is what its system pictures have
sed -e 's/name="Tv"/name="TvApk"/; s/export_format=1/export_format=0/; s/armeabi-v7a=true/armeabi-v7a=false/; s/arm64-v8a=true/arm64-v8a=false/; s/x86=false/x86=true/' -e 's/use_gradle_build=true/use_gradle_build=true/' game/export_presets.cfg > p && mv p game/export_presets.cfg
"$X" --headless --path game --export-release TvApk ../out/tv.apk > out/apk.txt 2>&1; [ -f out/tv.apk ] || { errs out/apk.txt; r 1051 ERROR "no APK for the TV emulator"; exit; }
emulator_start "system-images;android-34;android-tv;x86" tv_1080p || { r 1051 ERROR "the Android TV emulator did not start"; exit; }
adb install -r out/tv.apk; adb logcat -c; adb shell monkey -p app.blazium.tvtest -c android.intent.category.LEANBACK_LAUNCHER 1; for i in $(seq 40); do adb logcat -d | grep -q 'TVCHECK frame 60' && break; sleep 3; done; adb exec-out screencap -p > shots/tv.png
adb logcat -d | grep -E 'TVCHECK|AndroidRuntime|FATAL' | head; adb logcat -d | grep -q 'TVCHECK frame 60'; pf $? 1051 "the game starts from the TV home screen entry on an Android TV emulator" "the game does not draw 60 frames on an Android TV emulator"
