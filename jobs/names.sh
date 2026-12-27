editor; android t/names/game; cd t/names; mkdir -p out; A=$(ls -d $ANDROID_HOME/build-tools/* | sort -V | tail -1)/aapt2
"$X" --headless --path game --export-release Android ../out/plain.apk > out/plain.log 2>&1; "$X" --headless --path game --install-android-build-template --export-release AndroidGradle ../out/gradle.apk > out/gradle.log 2>&1
for a in plain gradle; do $A dump badging out/$a.apk > $a.txt 2>&1; grep -q "^application-label" $a.txt || { errs out/$a.log; tail -5 out/$a.log; r 1085 ERROR "no APK from the $a export"; continue; }; bad=
  for w in es:Juego es-ES:Juego iw:Mishak in:Permainan zh-HK:Youxi zh-TW:Youxi "zh:Page Size Test" "fr:Page Size Test"; do l=${w%%:*}; g=$(grep "^application-label-$l:" $a.txt | cut -d"'" -f2); echo "$a $l: '$g'"; [ "$g" = "${w#*:}" ] || bad="$bad $l='$g'"; done
  [ -z "$bad" ]; pf $? 1085 "$a export: right app name for Spanish (Spain), Hebrew, Indonesian and Chinese" "$a export: wrong name for$bad"; done
