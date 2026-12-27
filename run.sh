#!/bin/bash
# run.sh JOB: runs jobs/JOB.sh. A ticket that should have a result here and has none gets ERROR.
JOB=$1; [ -n "$KEY" ] && JOB=$1-$KEY; export JOB
( . ./lib.sh; . jobs/$1.sh )
. ./lib.sh
L=$(sed -n "s/^$JOB: *//p" tickets-by-job.txt); for t in ${L:-$(sed -n "s/^$1: *//p" tickets-by-job.txt)}; do grep -q "^$t|" results/$JOB.txt 2>/dev/null || r $t ERROR "the check gave no result"; done
cat results/$JOB.txt; ! grep -q '|\(FAIL\|ERROR\)|' results/$JOB.txt
