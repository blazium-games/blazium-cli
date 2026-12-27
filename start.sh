#!/bin/bash
# start.sh VERSION [JOB...]: checks the public files of a release, all of it or only these jobs.
# Example: bash start.sh 0.9.160 ioscrash ioscrashsim slowstart. The result is the table at the end of the run.
set -e; cd "$(dirname "$0")"; V=${1#v}; shift; case "$V" in [0-9]*.[0-9]*.[0-9]*) ;; *) echo "Which version? Example: bash start.sh 0.9.160"; exit 1;; esac
curl -fsSIL -o /dev/null "https://github.com/blazium-games/blazium/releases/download/v$V/BlaziumEditor_v${V}_linux.x86_64.zip" || { echo "$V is not public yet."; exit 1; }
B=$(git branch --show-current); git pull -q --ff-only origin "$B"; echo "$V" > version.txt; rm -f only.txt trial.txt; [ $# = 0 ] || printf '%s\n' "$@" > only.txt
git add -A version.txt; git add only.txt 2>/dev/null || git rm -q --cached --ignore-unmatch only.txt; git rm -q --cached --ignore-unmatch trial.txt
git -c user.name=Bioblaze -c user.email=368680626+blazikin-dev@users.noreply.github.com commit -q --allow-empty -m "Check the public $V files${*:+: $*}"; git push -q origin "$B"; echo "Started: https://github.com/blazium-games/blazium-cli/actions?query=branch%3A$B"
