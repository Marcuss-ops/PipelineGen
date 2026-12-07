#!/usr/bin/env bash
# db-growth.sh — growth metrics for the SQLite planes the retention plan
# (internal/platform/sqlite/retention_plans.go) bounds. Ticket 10.
#
# Read-only by default: every query runs on a `mode=ro` connection, and no
# file is written unless --record is passed. The numbers produced here are
# the input of the offline VACUUM plan (docs/operations/db-offline-vacuum-and-growth.md).
#
# Output per plane: file size, WAL size, reclaimable bytes
# (freelist_count * page_size), table/row totals, oldest row age, and — when
# a history file exists — the measured growth in MB/day.
#
# Usage:
#   scripts/ops/db-growth.sh                     # report only
#   scripts/ops/db-growth.sh --verbose           # per-table rows and age
#   scripts/ops/db-growth.sh --record            # append a sample to history
#   scripts/ops/db-growth.sh --record --check    # cron mode: exit 1 on breach
#   scripts/ops/db-growth.sh --json              # machine-readable
#
# Exit codes: 0 ok, 1 threshold breached (--check), 2 usage/tooling error.
set -euo pipefail

prog="$(basename "$0")"
data_dir="${VELOX_DATA_DIR:-./data}"
history_file=""
json=0
check=0
record=0
verbose=0
window_hours=36
max_jobs_mb=1024
max_growth_mb_per_day=200
vacuum_hint_pct=10

usage() {
    cat <<'EOF'
usage: db-growth.sh [options]

  --data-dir DIR            data root (default $VELOX_DATA_DIR or ./data)
  --history FILE            history TSV (default <data-dir>/db-growth-history.tsv)
  --record                  append one sample per plane to the history file
  --check                   exit 1 when a growth threshold is breached
  --json                    emit JSON instead of the human summary
  --verbose                 list every table with row count and oldest row
  --window-hours N          baseline window for growth (default 36)
  --max-jobs-mb N           jobs.db absolute size alert (default 1024)
  --max-growth-mb-per-day N growth alert per plane (default 200)
  --vacuum-hint-pct N       freelist percentage that cues an offline VACUUM
                            (default 10; informational, never fails --check)
  -h, --help                this text

Metric contract (mirrors the ticket-10 alert spec):
  pipelinegen_db_size_bytes{plane}        file size
  pipelinegen_db_wal_bytes{plane}         -wal size (0 when absent)
  pipelinegen_db_reclaimable_bytes{plane} freelist_count * page_size
  pipelinegen_db_rows{plane,table}        row count
  pipelinegen_db_oldest_row_days{plane,table}
  pipelinegen_db_growth_bytes_per_day{plane}
EOF
}

while [ $# -gt 0 ]; do
    case "$1" in
        --data-dir) data_dir="$2"; shift 2 ;;
        --history) history_file="$2"; shift 2 ;;
        --window-hours) window_hours="$2"; shift 2 ;;
        --max-jobs-mb) max_jobs_mb="$2"; shift 2 ;;
        --max-growth-mb-per-day) max_growth_mb_per_day="$2"; shift 2 ;;
        --vacuum-hint-pct) vacuum_hint_pct="$2"; shift 2 ;;
        --record) record=1; shift ;;
        --check) check=1; shift ;;
        --json) json=1; shift ;;
        --verbose) verbose=1; shift ;;
        -h|--help) usage; exit 0 ;;
        *) echo "$prog: unknown argument: $1" >&2; usage >&2; exit 2 ;;
    esac
done

command -v sqlite3 >/dev/null 2>&1 || {
    echo "$prog: sqlite3 not found in PATH" >&2
    exit 2
}

if [ -z "$history_file" ]; then
    history_file="${data_dir%/}/db-growth-history.tsv"
fi

now_epoch="$(date -u +%s)"
now_iso="$(date -u +%Y-%m-%dT%H:%M:%SZ)"

# plane|path — keep in sync with storage-data-layout.md.
planes=(
    "media|${data_dir%/}/media/media.db.sqlite"
    "jobs|${data_dir%/}/jobs/jobs.db.sqlite"
    "observability|${data_dir%/}/observability/api_requests.db.sqlite"
    "cache|${data_dir%/}/cache/cache.db.sqlite"
)

sqlite_ro() {
    # $1 = path, $2 = SQL. --readonly cannot write the WAL, which is exactly
    # what an ops report must not do.
    sqlite3 -readonly -cmd ".timeout 2000" "$1" "$2"
}

# FTS shadow tables (X_data, X_idx, ...) double-count the index and their
# row counts are meaningless; dbstat shows the bytes under the index itself.
is_shadow_table() {
    case "$1" in
        *_data|*_idx|*_content|*_docsize|*_config|*_segments|*_segdir|*_stat) return 0 ;;
        *) return 1 ;;
    esac
}

# Timestamp column priority: one of these exists on every table the retention
# plan touches. Kept as data, not code, so a new table only needs its column
# in this list to be observed.
time_columns=(created_at completed_at failed_at observed_at recorded_at captured_at updated_at ts at timestamp)

first_time_column() {
    local path="$1" table="$2" col cols
    cols="$(sqlite_ro "$path" "select name from pragma_table_info('${table//\'/\'\'}');" 2>/dev/null)" || return 1
    for col in "${time_columns[@]}"; do
        if printf '%s\n' "$cols" | grep -qx "$col"; then
            printf '%s' "$col"
            return 0
        fi
    done
    return 1
}

report_error=0
breaches=()

if [ "$json" -eq 1 ]; then
    printf '{"generated_at":"%s","data_dir":"%s","window_hours":%d,"planes":[' \
        "$now_iso" "$data_dir" "$window_hours"
else
    printf '=== db growth report %s (data: %s) ===\n' "$now_iso" "$data_dir"
fi

first_plane=1
for entry in "${planes[@]}"; do
    plane="${entry%%|*}"
    path="${entry#*|}"

    if [ ! -f "$path" ]; then
        if [ "$json" -eq 1 ]; then
            [ "$first_plane" -eq 0 ] && printf ','
            first_plane=0
            printf '{"plane":"%s","path":"%s","error":"missing"}' "$plane" "$path"
        else
            printf '%-14s %s (missing)\n' "$plane" "$path"
        fi
        continue
    fi

    size_bytes="$(stat -c %s "$path")"
    wal_bytes=0
    [ -f "${path}-wal" ] && wal_bytes="$(stat -c %s "${path}-wal")"

    if ! pragmas="$(sqlite_ro "$path" \
        "select (select * from pragma_page_count), (select * from pragma_page_size), (select * from pragma_freelist_count), (select * from pragma_auto_vacuum);" 2>&1)"; then
        if [ "$json" -eq 1 ]; then
            [ "$first_plane" -eq 0 ] && printf ','
            first_plane=0
            printf '{"plane":"%s","path":"%s","error":%s}' "$plane" "$path" "$(printf '%s' "$pragmas" | sed 's/\\/\\\\/g; s/"/\\"/g' | awk '{printf "\"%s\"", $0}')"
        else
            printf '%-14s %s (unreadable: %s)\n' "$plane" "$path" "$pragmas"
        fi
        report_error=1
        continue
    fi

    IFS='|' read -r page_count page_size freelist auto_vacuum <<<"$pragmas"
    reclaimable=$((freelist * page_size))
    if [ "$size_bytes" -gt 0 ]; then
        freelist_pct="$(awk -v r="$reclaimable" -v s="$size_bytes" 'BEGIN { printf "%.1f", 100*r/s }')"
    else
        freelist_pct="0.0"
    fi

    tables="$(sqlite_ro "$path" "select name from sqlite_master where type='table' and name not like 'sqlite_%' order by name;" 2>/dev/null || true)"

    rows_total=0
    oldest_days=0
    table_json=""
    table_lines=""
    while IFS= read -r table; do
        [ -n "$table" ] || continue
        is_shadow_table "$table" && continue

        count="$(sqlite_ro "$path" "select count(*) from \"$table\";" 2>/dev/null || echo "?")"
        if [ "$count" != "?" ]; then
            rows_total=$((rows_total + count))
        fi

        age="-"
        col="$(first_time_column "$path" "$table" || true)"
        if [ -n "$col" ] && [ "$count" != "0" ] && [ "$count" != "?" ]; then
            # Rows before 2000 are zero-value timestamps (job_registry_metrics
            # has 1970-01-01 rows written with a nil time), not real history:
            # including them would make the retention-lag metric meaningless.
            age="$(sqlite_ro "$path" \
                "select case when min(\"$col\") is null then '' else printf('%.1f', max(0, julianday('now') - julianday(min(\"$col\")))) end from \"$table\" where datetime(\"$col\") >= '2000-01-01';" \
                2>/dev/null || true)"
            [ -n "$age" ] || age="-"
        fi
        if [ "$age" != "-" ] && awk -v a="$age" -v o="$oldest_days" 'BEGIN { exit !(a+0 > o+0) }'; then
            oldest_days="$age"
        fi

        if [ "$verbose" -eq 1 ]; then
            table_lines+="$(printf '  %-38s %10s rows  oldest %s d\n' "$table" "$count" "$age")"$'\n'
        fi
        if [ "$json" -eq 1 ]; then
            [ -n "$table_json" ] && table_json+=","
            age_json="null"
            [ "$age" != "-" ] && age_json="$age"
            table_json+="{\"name\":\"$table\",\"rows\":${count/\\?/null},\"oldest_days\":$age_json}"
        fi
    done <<<"$tables"

    # Growth: first sample inside the window, compared with the current size.
    growth_mb_per_day=""
    growth_hours=""
    if [ -f "$history_file" ]; then
        first_ts=""
        first_size=""
        while IFS=$'\t' read -r ts hplane hsize _; do
            [ "$hplane" = "$plane" ] || continue
            [ "$ts" = "ts" ] && continue
            e="$(date -u -d "$ts" +%s 2>/dev/null)" || continue
            [ "$e" -ge $((now_epoch - window_hours * 3600)) ] || continue
            if [ -z "$first_ts" ] || [ "$e" -lt "$first_ts" ]; then
                first_ts="$e"
                first_size="$hsize"
            fi
        done <"$history_file"
        if [ -n "$first_ts" ]; then
            growth_hours="$(awk -v a="$now_epoch" -v b="$first_ts" 'BEGIN { printf "%.1f", (a-b)/3600 }')"
            if awk -v h="$growth_hours" 'BEGIN { exit !(h+0 >= 1) }'; then
                growth_mb_per_day="$(awk -v n="$size_bytes" -v f="$first_size" -v h="$growth_hours" \
                    'BEGIN { printf "%.1f", (n-f)*24/h/1048576 }')"
            fi
        fi
    fi

    if [ "$record" -eq 1 ]; then
        if [ ! -f "$history_file" ]; then
            mkdir -p "$(dirname "$history_file")"
            printf 'ts\tplane\tsize_bytes\twal_bytes\tfreelist_bytes\ttables\trows\toldest_days\n' >>"$history_file"
        fi
        printf '%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n' \
            "$now_iso" "$plane" "$size_bytes" "$wal_bytes" "$reclaimable" \
            "$(printf '%s\n' "$tables" | grep -c . || true)" "$rows_total" "$oldest_days" >>"$history_file"
    fi

    if [ "$json" -eq 1 ]; then
        [ "$first_plane" -eq 0 ] && printf ','
        first_plane=0
        printf '{"plane":"%s","path":"%s","size_bytes":%s,"wal_bytes":%s,"reclaimable_bytes":%s,"freelist_pct":%s,"auto_vacuum":%s,"rows":%s,"oldest_days":%s,"growth_mb_per_day":%s,"tables":[%s]}' \
            "$plane" "$path" "$size_bytes" "$wal_bytes" "$reclaimable" "$freelist_pct" "$auto_vacuum" \
            "$rows_total" "$oldest_days" "${growth_mb_per_day:-null}" "$table_json"
    else
        printf '%-14s %8.1f MB  wal %6.1f MB  reclaimable %7.1f MB (%s%%)  auto_vacuum=%s  rows %s  oldest %s d' \
            "$plane" "$(awk -v b="$size_bytes" 'BEGIN { print b/1048576 }')" \
            "$(awk -v b="$wal_bytes" 'BEGIN { print b/1048576 }')" \
            "$(awk -v b="$reclaimable" 'BEGIN { print b/1048576 }')" "$freelist_pct" "$auto_vacuum" \
            "$rows_total" "$oldest_days"
        if [ -n "$growth_mb_per_day" ]; then
            printf '  growth %s MB/d (%sh)' "$growth_mb_per_day" "$growth_hours"
        else
            printf '  growth n/a'
        fi
        printf '\n'
        [ "$verbose" -eq 1 ] && [ -n "$table_lines" ] && printf '%s' "$table_lines"
        if awk -v p="$freelist_pct" -v t="$vacuum_hint_pct" 'BEGIN { exit !(p+0 >= t+0) }'; then
            printf '  ↳ freelist ≥ %s%%: cue for the offline VACUUM plan\n' "$vacuum_hint_pct"
        fi
    fi

    if [ "$check" -eq 1 ]; then
        if [ "$plane" = "jobs" ] && [ "$size_bytes" -gt $((max_jobs_mb * 1048576)) ]; then
            breaches+=("jobs.db ${max_jobs_mb} MB limit exceeded: $(awk -v b="$size_bytes" 'BEGIN { printf "%.1f", b/1048576 }') MB")
        fi
        if [ -n "$growth_mb_per_day" ] && awk -v g="$growth_mb_per_day" -v m="$max_growth_mb_per_day" 'BEGIN { exit !(g+0 > m+0) }'; then
            breaches+=("$plane growing ${growth_mb_per_day} MB/day (limit ${max_growth_mb_per_day})")
        fi
    fi
done

if [ "$json" -eq 1 ]; then
    printf '],"breaches":['
    first=1
    for b in "${breaches[@]}"; do
        [ "$first" -eq 0 ] && printf ','
        first=0
        printf '"%s"' "$(printf '%s' "$b" | sed 's/\\/\\\\/g; s/"/\\"/g')"
    done
    printf ']}\n'
else
    if [ "$record" -eq 1 ]; then
        printf 'history: %s\n' "$history_file"
    fi
    if [ "$check" -eq 1 ]; then
        if [ "${#breaches[@]}" -eq 0 ]; then
            printf 'check: ok\n'
        else
            for b in "${breaches[@]}"; do
                printf 'check: BREACH %s\n' "$b" >&2
            done
        fi
    fi
fi

if [ "$report_error" -eq 1 ]; then
    exit 2
fi
if [ "$check" -eq 1 ] && [ "${#breaches[@]}" -gt 0 ]; then
    exit 1
fi
exit 0
