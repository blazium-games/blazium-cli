#!/usr/bin/env bash
# Fail visibly if a mirror stalls. The enclosing workflow also bounds total time.
set -euo pipefail

# Only the Windows builds need MinGW. The all-target package pulled both
# architectures into every job, including native Linux builds.
packages=(build-essential)
case "$#:${1:-}:${2:-}" in
  0::|2:linux:amd64) ;;
  2:linux:386) packages+=(gcc-multilib g++-multilib) ;;
  2:windows:amd64) packages+=(gcc-mingw-w64-x86-64 g++-mingw-w64-x86-64) ;;
  2:windows:386) packages+=(gcc-mingw-w64-i686 g++-mingw-w64-i686) ;;
  *) echo "Unsupported build target" >&2; exit 2 ;;
esac

opts=(-o Acquire::Retries=3 -o Acquire::http::Timeout=30 -o Acquire::https::Timeout=30 -o DPkg::Lock::Timeout=120)
sudo apt-get "${opts[@]}" update
sudo apt-get "${opts[@]}" install -y "${packages[@]}"
