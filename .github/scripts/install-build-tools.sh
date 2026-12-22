#!/usr/bin/env bash
# Fail visibly if a mirror stalls. The enclosing workflow also bounds total time.
set -euo pipefail

packages=(build-essential)
if [[ "$#" -gt 0 ]]; then
  packages+=(mingw-w64)
  if [[ "$1" == linux && "$2" == 386 ]]; then
    packages+=(gcc-multilib g++-multilib)
  fi
fi

opts=(-o Acquire::Retries=3 -o Acquire::http::Timeout=30 -o Acquire::https::Timeout=30 -o DPkg::Lock::Timeout=120)
sudo apt-get "${opts[@]}" update
sudo apt-get "${opts[@]}" install -y "${packages[@]}"
