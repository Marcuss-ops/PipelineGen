#!/usr/bin/env bash
# Ri-renderizza a 7680x4320 i soggetti gia' toccati (clip tremolanti) e sostituisce
# i file su Drive: cestina quelli presenti nella cartella e ricarica i nuovi.
set -uo pipefail
HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$HERE"
mkdir -p logs
export FORCE_SUBJECT=1
export REPLACE_DRIVE=1
touch logs/reworked.txt

mapfile -t QUEUE < <(grep -vxFf logs/reworked.txt rework.txt 2>/dev/null)
echo "rework: ${#QUEUE[@]} soggetti, P=${CONCURRENCY:-4}"
[ "${#QUEUE[@]}" -eq 0 ] && exit 0
printf '%s\n' "${QUEUE[@]}" | xargs -P "${CONCURRENCY:-4}" -I{} bash -c \
  'nice -n 5 python3 run_subject.py "$1" >"logs/rework_$1.log" 2>&1; rc=$?; echo "$rc rework $1" >> logs/rework_status.txt; [ $rc -eq 0 ] && echo "$1" >> logs/reworked.txt' _ {}
echo "rework done"
