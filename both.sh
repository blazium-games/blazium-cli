#!/bin/bash
set -eo pipefail
. ./helpers.sh
editor
mkdir -p tpl out
gh run download "$RUN" -R blazium-games/blazium -n android-template-arm64 -D arm64
gh run download "$RUN" -R blazium-games/blazium -n android-template-arm32 -D arm32
unset GH_TOKEN
cp arm64/android_release.apk tpl/
cp arm64/android_release.apk tpl/android_debug.apk
cp arm64/android_source.zip tpl/
python3 - <<'PY'
from zipfile import ZipFile
with ZipFile("arm32/android_release.apk") as apk, ZipFile("tpl/android_source.zip","a") as template:
    libs = [n for n in apk.namelist() if n.startswith("lib/armeabi-v7a/") and n.endswith(".so")]
    assert libs
    for name in libs:
        print("Add",name)
        template.writestr("libs/release/"+name[4:],apk.read(name))
PY
android t/tv/game
cd t/tv
"$X" --headless --path game --install-android-build-template --export-release Tv "$ROOT/out/tv.aab" > "$ROOT/out/tv.log" 2>&1 || { tail -40 "$ROOT/out/tv.log"; exit 1; }
cd "$ROOT/out"
unzip -Z1 tv.aab | grep -E '^base/lib/.+\.so$'
for abi in armeabi-v7a arm64-v8a; do unzip -Z1 tv.aab | grep "^base/lib/$abi/"; done
result=0
for target in google-play android-tv; do
    "$ROOT/checker" deploy check --for "$target" tv.aab | tee "$target.txt" || result=1
done
exit "$result"
