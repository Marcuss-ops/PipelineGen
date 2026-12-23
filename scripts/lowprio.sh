#!/usr/bin/env bash
# lowprio.sh — run a heavy host task (go test/build, pip, repack) without
# starving the live render pipeline.
#
# 2026-12-23: a `git gc --aggressive` on the 10.6 GiB parent pack saturated
# 4-5 cores and half the RAM for 47 minutes while the service was rendering.
# Any build/test run by an agent or an operator must go through this wrapper:
# capped parallelism, low CPU and idle IO priority.
#
# Usage:
#   scripts/lowprio.sh go test ./internal/...
#   GOMAXPROCS=2 scripts/lowprio.sh go build ./...
set -Eeuo pipefail

if [[ $# -eq 0 ]]; then
    echo "usage: lowprio.sh <command> [args...]" >&2
    exit 2
fi

export GOMAXPROCS="${GOMAXPROCS:-2}"
export GOMEMLIMIT="${GOMEMLIMIT:-4GiB}"

exec nice -n "${LOWPRIO_NICE:-15}" ionice -c3 "$@"
