#!/usr/bin/env bash
# Run a released engine and standalone SDK as an ordinary user, on loopback only.
set -euo pipefail
editor=$(realpath "${1:?path to the published standard Linux editor}")
mkdir -p "${2:?evidence directory}"
evidence=$(realpath "$2")
source_dir=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d "${RUNNER_TEMP:-/tmp}/native-reports.XXXXXXXX")
trap 'rm -rf -- "$work"' EXIT
mkdir "$work/project" "$work/profile"
cp "$source_dir/"{project.godot,trial.gd} "$work/project/"
cp "$source_dir/verify.py" "$work/"
cp "$source_dir/game.blaze" "$work/"
cp "$editor" "$work/engine"
chmod +x "$work/engine"
cd "$work"
curl --fail --location --silent --show-error --retry 3 https://github.com/blazium-games/games_sdk/releases/download/sdk-v2.4.16/redistributable-linux64.zip -o sdk.zip
echo '212dff2e3ea6e9062441c7d844253fab01bf26aed2a685fc3609d7a7ab796fdc  sdk.zip' | sha256sum -c -
python3 - <<'PY'
import zipfile
from pathlib import Path
with zipfile.ZipFile("sdk.zip") as z:
    name, = (n for n in z.namelist() if Path(n).name == "libblazium_api.so")
    Path("libblazium_api.so").write_bytes(z.read(name))
PY
sha256sum engine sdk.zip libblazium_api.so | tee "$evidence/digests.txt"
sudo unshare --net -- bash -ceu '
  ip link set lo up
  exec runuser -u "$1" -- env -i PATH=/usr/bin:/bin HOME="$PWD/profile" LANG=C.UTF-8 LIBGL_ALWAYS_SOFTWARE=1 timeout 165 xvfb-run -a python3 -IB verify.py "$2" "$3"
' bash "$(id -un)" "$evidence" "${3:-fixed}" | tee "$evidence/report.log"
grep -Fxq "PASS ${3:-fixed}" "$evidence/report.log"
