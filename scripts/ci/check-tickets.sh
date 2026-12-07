#!/usr/bin/env bash
# check-tickets.sh — fail-closed hygiene for the canonical ticket indexes.
#
# It checks the paths passed as arguments (default: the master index and the
# audit-lean-20261207 directory):
#   - every local markdown link resolves;
#   - every audit ticket declares Stato, Priorità and Area.
#
# The legacy ticket directories are intentionally NOT in the default scope:
# many predate the status contract. Point the script at them explicitly when
# they are migrated. This is the CI half of ticket 13; the human half is
# docs/tickets/00-INDEX.md.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$root"

paths=("$@")
if [ "${#paths[@]}" -eq 0 ]; then
    paths=(docs/tickets/00-INDEX.md docs/tickets/audit-lean-20261207)
fi

fail=0
files=()
for path in "${paths[@]}"; do
    if [ -d "$path" ]; then
        while IFS= read -r -d '' file; do
            files+=("$file")
        done < <(find "$path" -type f -name '*.md' -print0 | sort -z)
    elif [ -f "$path" ]; then
        files+=("$path")
    else
        echo "❌ check-tickets: missing path $path" >&2
        fail=1
    fi
done

for file in "${files[@]}"; do
    base="$(basename "$file")"
    # The two index/plan files are not tickets: they aggregate the others.
    if [[ "$file" == docs/tickets/audit-lean-20261207/* ]] &&
        [[ "$base" != "00-INDEX.md" && "$base" != "PIANO-COMPLETAMENTO.md" ]]; then
        for field in "Stato" "Priorità" "Area"; do
            if ! grep -qE "^\\*\\*${field}:\\*\\*" "$file"; then
                echo "❌ $file: missing **${field}:**" >&2
                fail=1
            fi
        done
        # A ticket declared closed must carry its proof. IMPLEMENTATO alone is
        # not closed: it may still be a working tree waiting for commit/deploy.
        if grep -qE '^\*\*Stato:\*\*.*(FATTO|RISOLTO)' "$file" &&
            ! grep -qE '^\*\*Evidenza:\*\*' "$file"; then
            echo "❌ $file: closed status without **Evidenza:**" >&2
            fail=1
        fi
    fi

    # Every local markdown link must resolve relative to its own file.
    while IFS= read -r link; do
        target="${link#](}"
        target="${target%)}"
        case "$target" in
            http://* | https://* | mailto:* | \#*) continue ;;
        esac
        target="${target%%#*}"
        [ -z "$target" ] && continue
        if [[ "$target" == /* ]]; then
            resolved="$root$target"
        else
            resolved="$(dirname "$file")/$target"
        fi
        if [ ! -e "$resolved" ]; then
            echo "❌ $file: broken link $target" >&2
            fail=1
        fi
    done < <(grep -oE '\]\([^)]+\)' "$file" || true)
done

if [ "$fail" -ne 0 ]; then
    echo "❌ check-tickets: FAILED" >&2
    exit 1
fi
echo "✅ check-tickets: ${#files[@]} file(s) OK"
