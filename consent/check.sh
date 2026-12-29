#!/usr/bin/env bash
set -euo pipefail
[[ $# == 2 && $1 == /* && $2 == /* && -x $1 ]] || {
    echo 'Usage: bash consent/check.sh /absolute/editor /absolute/evidence' >&2
    exit 2
}
here=$(cd -- "$(dirname -- "$0")" && pwd)
work=$(mktemp -d)
mkdir -p "$work/home" "$work/project" "$2"
cp "$here"/{project.godot,check.gd,check.tscn} "$work/project/"
env -i PATH="$PATH" HOME="$work/home" LANG=C.UTF-8 LIBGL_ALWAYS_SOFTWARE=1 \
    timeout 90s xvfb-run -a -s '-screen 0 1280x900x24 -nolisten tcp' \
    "$1" --path "$work/project" --display-driver x11 --rendering-method gl_compatibility \
    --audio-driver Dummy --max-fps 30 --quit-after 600 -- "$2" 2>&1 | tee "$2/check.log"
grep -Fxq 'PASS consent viewport' "$2/check.log"
for shot in baseline node2d moved-zoomed plain-node sized-control; do
    test -s "$2/$shot.png"
done
