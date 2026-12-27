#!/bin/bash
# build.sh source: gets the engine. build.sh compile FLAGS: builds it with the cache in sc.
set -e; E=378555c303587f0151b01cd0357f80dc49a58440
case $1 in
source)
  git init -q e; cd e; git remote add origin https://github.com/blazium-games/blazium.git; git fetch -q --depth 1 origin $E; git checkout -q FETCH_HEAD; git submodule update --init --recursive --depth 1
  sudo apt-get update -q; sudo apt-get install -yq libwayland-bin > /dev/null; pip install -q scons zstandard || pip install -q --break-system-packages scons zstandard
  python3 misc/scripts/install_accesskit.py > /dev/null 2>&1 && echo A=yes >> $GITHUB_ENV || echo A=no >> $GITHUB_ENV;;
compile)
  shift; cd e; case " $* " in *platform=android*) a=;; *) a=accesskit=$A;; esac
  scons "$@" $a cache_path=../sc cache_limit=2048 progress=no -j4 > ../b.txt 2>&1 || { grep -a "error" ../b.txt | head -30 || true; tail -30 ../b.txt; exit 1; }
  grep -a "WARNING" ../b.txt | head -5 || true; ls -la bin || true;;
esac
