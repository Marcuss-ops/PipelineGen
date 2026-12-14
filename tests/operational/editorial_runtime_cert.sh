#!/usr/bin/env bash
# tests/operational/editorial_runtime_cert.sh — runtime certification of the
# editorial pipeline (text → entities → images → persistence → timing).
#
# One payload, one real script.generate job, and a persisted evidence bundle:
#   report.json / REPORT.md / contact-sheet.html / images/ / full.json
# under ops/jobs/runtime_editorial_certification/results/<run>/.
#
# Checks (RT-001 unless noted):
#   RT001-SCENES          exact scene count and order
#   RT001-WORDS-TOTAL     total narration inside the requested window
#   RT001-WORDS-SCENE     every scene inside its own window
#   RT001-LANG-IT         Italian source language + Italian scene text
#   RT001-PERSIST         script readable back from GET /api/scripts/{id}
#   RT001-NER-MAIN        every expect.persons[name] extracted
#   RT002-CANON-ALIAS     RT-002: alias forms collapse to one canonical id
#   RT001-NER-ALIAS       every declared alias maps to its canonical person
#   RT001-NEG-PERSON      expect_no_person: zero PERSON identities, zero portraits
#   RT001-DATES           expect.dates present in the narration (empty = NOT_RUN)
#   RT001-IMG-QUERY       every entity image carries a query naming its entity
#   RT001-IMG-VERIFIED    selected images carry a verified/accepted verdict
#   RT001-IMG-BYTES       local CAS bytes exist and decode (ffprobe w/h > 0)
#   RT001-TITLE           proper titles from source_text survive narration
#   RT001-IMG-ASSETID     stable asset_id + content_sha256 per image
#   RT001-IMG-DRIVE       every selected image has a public Drive link
#   RT001-IMG-MAIN        expect.images.required_persons_bound bound to an image
#   RT001-IMG-DELIVERY    CAS-first: bytes + sha always, Drive only when required
#   RT001-TIMING          entity mentions have valid local/absolute timing
#   RT004-REUSE           second warm run reuses the catalog: no provider search,
#                         no new upload, no duplicate Drive link (--warm)
#   RT004-UPLOAD-METRIC   the new-upload counter agrees with the Drive links
#
# Every expectation comes from a per-case JSON file; nothing is hardcoded.
#   bash tests/operational/editorial_runtime_cert.sh \
#     --payload .../01-totti-it.generate.json \
#     --expect  .../expect/01-totti-it.expect.json --label totti-it
#
# Usage:
#   bash tests/operational/editorial_runtime_cert.sh
#   bash tests/operational/editorial_runtime_cert.sh --payload FILE --expect FILE --label NAME
#   bash tests/operational/editorial_runtime_cert.sh --warm      # RT-004
#   bash tests/operational/editorial_runtime_cert.sh --cold      # force refresh
#   bash tests/operational/editorial_runtime_cert.sh --matrix FILE  # media_mode x scope x required
#   bash tests/operational/editorial_runtime_cert.sh --dry
#
# Without --expect the Albano payload keeps its historical expectations and
# prints "DEPRECATED default case"; any other payload exits 2.
#
# Exit codes: 0 all checks PASS, 1 at least one FAIL, 2 setup/preflight error,
# 3 no FAIL but at least one NOT_RUN (an unexecuted check is never green),
# 124 timeout.

set -Eeuo pipefail

DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
ROOT=$(cd "$DIR/../.." && pwd)

PAYLOAD=""
LABEL=""
EXPECT_FILE=""
MATRIX_FILE=""
HELP_FLAG=0
WARM=0
COLD=0
LIB_ARGS=()
while (( $# > 0 )); do
    case "$1" in
        --warm) WARM=1 ;;
        --cold) COLD=1 ;;
        --dry) LIB_ARGS+=(--dry) ;;
        -h|--help) LIB_ARGS+=(-h); HELP_FLAG=1 ;;
        --payload) shift; PAYLOAD="${1:-}" ;;
        --payload=*) PAYLOAD="${1#*=}" ;;
        --expect) shift; EXPECT_FILE="${1:-}" ;;
        --expect=*) EXPECT_FILE="${1#*=}" ;;
        --matrix) shift; MATRIX_FILE="${1:-}" ;;
        --matrix=*) MATRIX_FILE="${1#*=}" ;;
        --label) shift; LABEL="${1:-}" ;;
        --label=*) LABEL="${1#*=}" ;;
        *) printf 'setup error: unknown flag %s\n' "$1" >&2; exit 2 ;;
    esac
    shift
done
set -- ${LIB_ARGS[@]+"${LIB_ARGS[@]}"}

DEFAULT_PAYLOAD="$ROOT/ops/jobs/runtime_editorial_certification/rt001-albano-romina-5scene.generate.json"
PAYLOAD="${PAYLOAD:-$DEFAULT_PAYLOAD}"
[[ -r "$PAYLOAD" ]] || { printf 'setup error: payload non leggibile: %s\n' "$PAYLOAD" >&2; exit 2; }
LABEL="${LABEL:-$(basename "$PAYLOAD" .generate.json)}"

# Historical Albano expectations. They are the ONLY built-in case, and they are
# expressed in the same shape as a per-case expect file so the checks below
# never branch on the case name.
DEFAULT_EXPECT='{
  "language": "it",
  "expect_no_person": false,
  "persons": ["Al Bano", "Romina Power", "Ylenia Carrisi"],
  "aliases": {
    "Al Bano": ["Al Bano", "Albano Carrisi", "Al Bano Carrisi"],
    "Romina Power": ["Romina Power", "Romina"],
    "Ylenia Carrisi": ["Ylenia Carrisi", "Ylenia", "Ylenia Maria Sole"]
  },
  "other_entities": {},
  "dates": ["1970", "1984", "1994", "2013"],
  "total_words": {"min": 400, "max": 700},
  "images": {"drive_required": true, "required_persons_bound": ["Al Bano", "Romina Power", "Ylenia Carrisi"]}
}'
if [[ -n "$EXPECT_FILE" ]]; then
    [[ -r "$EXPECT_FILE" ]] || { printf 'setup error: expect non leggibile: %s\n' "$EXPECT_FILE" >&2; exit 2; }
    jq -e 'type == "object"' "$EXPECT_FILE" >/dev/null 2>&1 || { printf 'setup error: expect non è un oggetto JSON: %s\n' "$EXPECT_FILE" >&2; exit 2; }
    EXPECT_JSON=$(jq -c '.' "$EXPECT_FILE")
else
    EXPECT_FILE=""
    if [[ "$(readlink -f "$PAYLOAD")" == "$(readlink -f "$DEFAULT_PAYLOAD")" ]]; then
        if [[ "$HELP_FLAG" != "1" ]]; then
            printf 'DEPRECATED default case — --expect non fornito, uso le aspettative Albano\n' >&2
        fi
        EXPECT_JSON=$DEFAULT_EXPECT
    else
        printf 'setup error: --expect richiesto per payload non Albano: %s\n' "$PAYLOAD" >&2
        exit 2
    fi
fi
if [[ -n "$MATRIX_FILE" ]]; then
    [[ -r "$MATRIX_FILE" ]] || { printf 'setup error: matrix non leggibile: %s\n' "$MATRIX_FILE" >&2; exit 2; }
    jq -e 'type == "array" and length > 0' "$MATRIX_FILE" >/dev/null 2>&1 || { printf 'setup error: matrix deve essere un array non vuoto: %s\n' "$MATRIX_FILE" >&2; exit 2; }
fi
EXPECT_LANG=$(jq -r '.language // "it"' <<<"$EXPECT_JSON")
EXPECT_NO_PERSON=$(jq -r '.expect_no_person // false' <<<"$EXPECT_JSON")
EXPECT_PERSONS=$(jq -c '.persons // []' <<<"$EXPECT_JSON")
EXPECT_DATES=$(jq -c '.dates // []' <<<"$EXPECT_JSON")
EXPECT_BOUND=$(jq -c '.images.required_persons_bound // []' <<<"$EXPECT_JSON")
EXPECT_DRIVE_REQUIRED=$(jq -r '.images.drive_required // false' <<<"$EXPECT_JSON")

EXPECTED_SCENES=$(jq -r '.items[0].script_params.segments | length' "$PAYLOAD")
if [[ "$(jq -r '.scene_count // 0' <<<"$EXPECT_JSON")" =~ ^[1-9][0-9]*$ ]] && \
   [[ "$(jq -r '.scene_count' <<<"$EXPECT_JSON")" != "$EXPECTED_SCENES" ]]; then
    printf 'setup error: expect.scene_count=%s ma il payload ha %s scene\n' \
        "$(jq -r '.scene_count' <<<"$EXPECT_JSON")" "$EXPECTED_SCENES" >&2
    exit 2
fi
MIN_TOTAL="${MIN_TOTAL:-$(jq -r '.total_words.min // empty' <<<"$EXPECT_JSON" || true)}"
MIN_TOTAL="${MIN_TOTAL:-$(jq -r '.items[0].script_params.min_words // 400' "$PAYLOAD")}"
MAX_TOTAL="${MAX_TOTAL:-$(jq -r '.total_words.max // empty' <<<"$EXPECT_JSON" || true)}"
MAX_TOTAL="${MAX_TOTAL:-700}"
MIN_SCENE="${MIN_SCENE:-$(jq -r '[.items[0].script_params.segments[].min_words] | min' "$PAYLOAD")}"
MAX_SCENE="${MAX_SCENE:-$(jq -r '[.items[0].script_params.segments[].max_words] | max' "$PAYLOAD")}"
EXPECTED_IDS=$(jq -c '[.items[0].script_params.segments[].id]' "$PAYLOAD")

SMOKE_TIMEOUT_SECONDS="${SMOKE_TIMEOUT_SECONDS:-3600}"
SMOKE_POLL_TIMEOUT_SECONDS="${SMOKE_POLL_TIMEOUT_SECONDS:-3000}"
export SMOKE_TIMEOUT_SECONDS SMOKE_POLL_TIMEOUT_SECONDS
export SMOKE_HTTP_TIMEOUT_SECONDS="${SMOKE_HTTP_TIMEOUT_SECONDS:-60}"
if [[ -z "${VELOX_ADMIN_TOKEN:-}" ]]; then
    : "${TOKEN_FILE:?set TOKEN_FILE or run under scripts/with-velox-auth}"
fi
export TOKEN_FILE

# shellcheck disable=SC1091
source "$DIR/lib/common.sh"
smoke_require curl jq
smoke_require ffprobe file sha256sum

if [[ "${HELP_REQUESTED:-0}" == "1" ]]; then
    awk 'NR > 1 && /^#/ { sub(/^# ?/, ""); print; next } NR > 1 { exit }' "${BASH_SOURCE[0]}"
    exit 0
fi

RUN_ID="${LABEL}-$(date -u +%Y%m%dT%H%M%SZ)-${RANDOM}"
OUT_DIR="${RESULTS_DIR:-$ROOT/ops/jobs/runtime_editorial_certification/results}/$RUN_ID"
mkdir -p "$OUT_DIR/images"
chmod 700 "$OUT_DIR" "$OUT_DIR/images"

RUN_PAYLOAD="$OUT_DIR/payload.json"
FULL="$OUT_DIR/full.json"
RESULT_FILE="$OUT_DIR/result.json"
CHECKS_FILE="$OUT_DIR/checks.ndjson"
REPORT="$OUT_DIR/report.json"
REPORT_MD="$OUT_DIR/REPORT.md"
SHEET="$OUT_DIR/contact-sheet.html"
: > "$CHECKS_FILE"

make_payload() {
    local out="$1" run="$2" force="$3"
    jq --arg run "$run" --arg lab "$LABEL" --argjson force "$force" '
        .correlation_id = $run
        | .force_refresh = $force
        | .items[0].id = ($lab + "-" + $run)
    ' "$PAYLOAD" > "$out"
}

record() { # ID NAME STATUS OBSERVED EVIDENCE
    jq -cn --arg id "$1" --arg name "$2" --arg status "$3" \
        --arg observed "$4" --arg evidence "$5" \
        '{id: $id, name: $name, status: $status, observed: $observed, evidence: $evidence}' \
        >> "$CHECKS_FILE"
}
pass()   { printf '%sPASS%s  %-22s %s\n' "$GREEN" "$RESET" "$1" "${2:-}"; }
failed() { printf '%sFAIL%s  %-22s %s\n' "$RED" "$RESET" "$1" "${2:-}" >&2; }
notrun() { printf '%sN/R %s  %-22s %s\n' "$YELLOW" "$RESET" "$1" "${2:-}"; }

make_payload "$RUN_PAYLOAD" "$RUN_ID" "$([[ $COLD == 1 ]] && echo true || echo false)"

if [[ "$DRY_RUN" == "1" ]]; then
    printf '%sDRY RUN%s — payload: %s\n' "$CYAN" "$RESET" "$RUN_PAYLOAD"
    printf '  label        : %s\n' "$LABEL"
    printf '  expect       : %s\n' "${EXPECT_FILE:-built-in Albano (DEPRECATED)}"
    printf '  lingua       : %s  persone: %s  no-person: %s\n' "$EXPECT_LANG" "$EXPECT_PERSONS" "$EXPECT_NO_PERSON"
    printf '  drive        : %s  binding richiesti: %s\n' "$EXPECT_DRIVE_REQUIRED" "$EXPECT_BOUND"
    printf '  scene        : %s (%s..%s parole ciascuna; totale %s..%s)\n' \
        "$EXPECTED_SCENES" "$MIN_SCENE" "$MAX_SCENE" "$MIN_TOTAL" "$MAX_TOTAL"
    printf '  modello      : %s\n' "$(jq -r '.items[0].model' "$RUN_PAYLOAD")"
    printf '  api          : http://%s\n' "$SMOKE_API_BASE"
    printf '  warm reuse   : %s\n' "$( (( WARM == 1 )) && echo 'sì (due run)' || echo 'no' )"
    exit 0
fi

submit_and_wait() { # PAYLOAD_FILE JOB_OUT
    local payload_file="$1" job_out="$2" job_id
    smoke_curl POST "/api/script/preflight" --data-binary "@$payload_file" >/dev/null
    cp "$SMOKE_LAST_BODY" "$OUT_DIR/preflight-$(basename "$payload_file" .json).json"
    if [[ "$SMOKE_LAST_HTTP" != "200" ]] || ! jq -e '.ok == true' "$SMOKE_LAST_BODY" >/dev/null 2>&1; then
        smoke_echo_safe "$(cat "$SMOKE_LAST_BODY")" >&2
        printf '%sFAIL%s  preflight HTTP %s\n' "$RED" "$RESET" "$SMOKE_LAST_HTTP" >&2
        return 2
    fi
    export SMOKE_IDEMPOTENCY_KEY="${RUN_ID}-$(basename "$payload_file" .json)"
    smoke_curl POST "/api/script/generate" --data-binary "@$payload_file" >/dev/null
    unset SMOKE_IDEMPOTENCY_KEY
    cp "$SMOKE_LAST_BODY" "$OUT_DIR/submit-$(basename "$payload_file" .json).json"
    if [[ "$SMOKE_LAST_HTTP" != "200" && "$SMOKE_LAST_HTTP" != "202" ]]; then
        smoke_echo_safe "$(cat "$SMOKE_LAST_BODY")" >&2
        printf '%sFAIL%s  submit HTTP %s\n' "$RED" "$RESET" "$SMOKE_LAST_HTTP" >&2
        return 1
    fi
    job_id=$(jq -r '.job_id // .id // .job.id // empty' "$SMOKE_LAST_BODY")
    if [[ -z "$job_id" || "$job_id" == "null" ]]; then
        printf '%sFAIL%s  submit senza job_id\n' "$RED" "$RESET" >&2
        return 1
    fi
    printf '%s\n' "$job_id" > "$job_out"
    printf '  job: %s\n' "$job_id"
    if ! smoke_poll_terminal "$job_id"; then
        cp "$SMOKE_LAST_BODY" "$OUT_DIR/status-$(basename "$payload_file" .json).json"
        smoke_echo_safe "$(cat "$SMOKE_LAST_BODY")" >&2
        printf '%sFAIL%s  polling fallito o HTTP %s\n' "$RED" "$RESET" "$SMOKE_LAST_HTTP" >&2
        return 1
    fi
    cp "$SMOKE_LAST_BODY" "$OUT_DIR/status-$(basename "$payload_file" .json).json"
    local status
    status=$(printf '%s' "${SMOKE_LAST_STATUS:-}" | tr '[:upper:]' '[:lower:]')
    if [[ "$status" != "succeeded" && "$status" != "completed" ]]; then
        smoke_echo_safe "$(cat "$OUT_DIR/status-$(basename "$payload_file" .json).json")" >&2
        printf '%sFAIL%s  job terminato con stato %s\n' "$RED" "$RESET" "${SMOKE_LAST_STATUS:-unknown}" >&2
        return 1
    fi
    smoke_curl GET "/api/jobs/${job_id}/full" >/dev/null
    cp "$SMOKE_LAST_BODY" "$OUT_DIR/full-$(basename "$payload_file" .json).json"
    if [[ "$SMOKE_LAST_HTTP" != "200" ]]; then
        printf '%sFAIL%s  GET /full HTTP %s\n' "$RED" "$RESET" "$SMOKE_LAST_HTTP" >&2
        return 1
    fi
    return 0
}

extract_result() { # FULL_FILE OUT_FILE
    jq -c '.result.data.result // .result.result // .result.data.items[0].result // .result.items[0].result // .result // empty' \
        "$1" > "$2"
    [[ -s "$2" ]] && ! jq -e 'type == "null" or length == 0' "$2" >/dev/null 2>&1
}

if submit_and_wait "$RUN_PAYLOAD" "$OUT_DIR/job-id.txt"; then
    :
else
    rc=$?
    printf '%sFAIL%s  run principale non completato; evidenze in %s\n' "$RED" "$RESET" "$OUT_DIR" >&2
    exit "$rc"
fi
JOB_ID=$(cat "$OUT_DIR/job-id.txt")
cp "$OUT_DIR/full-$(basename "$RUN_PAYLOAD" .json).json" "$FULL"
extract_result "$FULL" "$RESULT_FILE" || {
    printf '%sFAIL%s  risultato assente in /full\n' "$RED" "$RESET" >&2
    exit 1
}

SCENE_TEXT_DEF='def scene_text: .text | if type == "object" then (.["it"] // (to_entries[0].value // "")) else (. // "") end;'

# ── RT-001: scenes, words, language ──────────────────────────────────────
OBSERVED_IDS=$(jq -c '[.scenes[]?.id]' "$RESULT_FILE")
if [[ "$(jq -r 'length' <<<"$OBSERVED_IDS")" == "$EXPECTED_SCENES" ]] && \
   jq -e --argjson want "$EXPECTED_IDS" '. == $want' <<<"$OBSERVED_IDS" >/dev/null; then
    pass RT001-SCENES "$OBSERVED_IDS"; record RT001-SCENES "Scene count and order" PASS "$OBSERVED_IDS" "$EXPECTED_IDS"
else
    failed RT001-SCENES "attese $EXPECTED_IDS, osservate $OBSERVED_IDS"
    record RT001-SCENES "Scene count and order" FAIL "$OBSERVED_IDS" "expected $EXPECTED_IDS"
fi

WORDS_JSON=$(jq -c "$SCENE_TEXT_DEF"'[.scenes[]? | ((scene_text) | [scan("[^\\s]+")] | length)]' "$RESULT_FILE")
TOTAL_WORDS=$(jq -r 'add // 0' <<<"$WORDS_JSON")
if (( TOTAL_WORDS >= MIN_TOTAL && TOTAL_WORDS <= MAX_TOTAL )); then
    pass RT001-WORDS-TOTAL "$TOTAL_WORDS ($MIN_TOTAL..$MAX_TOTAL)"
    record RT001-WORDS-TOTAL "Total narration words" PASS "$TOTAL_WORDS" "window $MIN_TOTAL..$MAX_TOTAL"
else
    failed RT001-WORDS-TOTAL "$TOTAL_WORDS fuori da $MIN_TOTAL..$MAX_TOTAL"
    record RT001-WORDS-TOTAL "Total narration words" FAIL "$TOTAL_WORDS" "window $MIN_TOTAL..$MAX_TOTAL"
fi

BAD_SCENES=$(jq -r --argjson min "$MIN_SCENE" --argjson max "$MAX_SCENE" \
    'to_entries | map(select(.value < $min or .value > $max) | "\(.key):\(.value)") | join(",")' <<<"$WORDS_JSON")
if [[ -z "$BAD_SCENES" ]]; then
    pass RT001-WORDS-SCENE "$WORDS_JSON"
    record RT001-WORDS-SCENE "Per-scene narration window" PASS "$WORDS_JSON" "window $MIN_SCENE..$MAX_SCENE"
else
    failed RT001-WORDS-SCENE "scene fuori finestra: $BAD_SCENES"
    record RT001-WORDS-SCENE "Per-scene narration window" FAIL "$WORDS_JSON" "outside $BAD_SCENES"
fi

LANG=$(jq -r '.source_language // .overlay_plan.language // ""' "$RESULT_FILE")
LANG_SCENES=$(jq -r --arg lang "$EXPECT_LANG" '[.scenes[]? | select((.text | type) == "object" and ((.text[$lang] // "") != ""))] | length' "$RESULT_FILE")
if [[ "$LANG" == "$EXPECT_LANG" && "$LANG_SCENES" == "$EXPECTED_SCENES" ]]; then
    pass RT001-LANG "source=$LANG scene_$EXPECT_LANG=$LANG_SCENES/$EXPECTED_SCENES"
    record RT001-LANG "Narration language" PASS "$LANG/$LANG_SCENES" "$EXPECTED_SCENES scenes"
else
    failed RT001-LANG "source=$LANG scene_$EXPECT_LANG=$LANG_SCENES/$EXPECTED_SCENES"
    record RT001-LANG "Narration language" FAIL "$LANG/$LANG_SCENES" "$EXPECTED_SCENES scenes"
fi

NARRATION=$(jq -r "$SCENE_TEXT_DEF"'[.scenes[]? | (scene_text)] | join("\n")' "$RESULT_FILE")

# ── RT-001: persistence ──────────────────────────────────────────────────
SCRIPT_ID=$(jq -r '.script_id // 0' "$RESULT_FILE")
if (( SCRIPT_ID > 0 )); then
    smoke_curl GET "/api/scripts/${SCRIPT_ID}" >/dev/null
    cp "$SMOKE_LAST_BODY" "$OUT_DIR/script-${SCRIPT_ID}.json"
    PERSIST_OK=0
    if [[ "$SMOKE_LAST_HTTP" == "200" ]] && jq -e --argjson id "$SCRIPT_ID" --argjson n "$EXPECTED_SCENES" --arg lang "$EXPECT_LANG" '
        .id == $id and (.language // "") == $lang and ((.sections // []) | length) == $n and
        ((.narrative_text // "") | length) > 0
    ' "$SMOKE_LAST_BODY" >/dev/null 2>&1; then
        PERSIST_OK=1
    fi
    if (( PERSIST_OK == 1 )); then
        pass RT001-PERSIST "script_id=$SCRIPT_ID"
        record RT001-PERSIST "Script persisted and readable" PASS "script_id=$SCRIPT_ID" "GET /api/scripts/$SCRIPT_ID"
    else
        failed RT001-PERSIST "script_id=$SCRIPT_ID non leggibile/coerente (HTTP $SMOKE_LAST_HTTP)"
        record RT001-PERSIST "Script persisted and readable" FAIL "$SCRIPT_ID" "HTTP $SMOKE_LAST_HTTP"
    fi
else
    failed RT001-PERSIST "script_id assente"
    record RT001-PERSIST "Script persisted and readable" FAIL "0" "no script_id"
fi

# ── RT-001 / RT-002: entities and canonicalization ───────────────────────
PERSONS=$(jq -c '
    if ([.segments[]?.insights.entities[]?] | length) > 0 then
        [.segments[]?.insights.entities[]? | select((.type // "" | ascii_upcase) == "PERSON") | (.value // .text // empty)] | unique
    else
        [.entities.persons[]?.value] | unique
    end
' "$RESULT_FILE")
MISSING_PERSONS=$(jq -r --argjson persons "$PERSONS" '
    . as $expect
    | [ .persons[]? | . as $want
        | select(($persons | map(ascii_downcase) | index($want | ascii_downcase)) == null)
        | $want ]
' <<<"$EXPECT_JSON")
if [[ "$(jq -r 'length' <<<"$EXPECT_PERSONS")" == "0" ]]; then
    notrun RT001-NER-MAIN "expect.persons vuoto"
    record RT001-NER-MAIN "Expected persons extracted" NOT_RUN "" "expect.persons empty"
elif [[ "$(jq -r 'length' <<<"$MISSING_PERSONS")" == "0" ]]; then
    pass RT001-NER-MAIN "$PERSONS"
    record RT001-NER-MAIN "Expected persons extracted" PASS "$PERSONS" "$(jq -c '.persons' <<<"$EXPECT_JSON")"
else
    failed RT001-NER-MAIN "mancano: $MISSING_PERSONS"
    record RT001-NER-MAIN "Expected persons extracted" FAIL "$MISSING_PERSONS" "$(jq -c '.persons' <<<"$EXPECT_JSON")"
fi

ENTITY_MAP=$(jq -c '
    if ([.segments[]?.insights.entities[]?] | length) > 0 then
        [.segments[] as $s | $s.insights.entities[]? | {
            t: (.value // .text // ""),
            c: (.canonical_entity_id // .canonical_id // .identity_id // ""),
            scene: ($s.scene_id // $s.segment_id // $s.position // "")
        }]
    else
        [.scenes[] as $s | $s.annotations.primary_entities[]? | {t: .text, c: .canonical_entity_id, scene: $s.id}]
    end
' "$RESULT_FILE")
canon_group() { # NAMES_JSON
    jq -c --argjson names "$1" '[.[] | select(.t as $t | $names | index($t)) | .c] | unique' <<<"$ENTITY_MAP"
}
# RT002 checks alias SURFACE coverage: a declared form that the narration uses
# must appear as an extracted mention. RT001-NER-ALIAS (below) checks that all
# those forms collapse onto one canonical id.
ALIAS_SURFACE_MISS=()
ALIAS_SURFACE_SEEN=0
while IFS=$'\t' read -r person forms; do
    [[ -z "$person" ]] && continue
    while IFS= read -r form; do
        [[ -z "$form" ]] && continue
        grep -Fq "$form" <<<"$NARRATION" || continue
        ALIAS_SURFACE_SEEN=$((ALIAS_SURFACE_SEEN + 1))
        jq -e --arg form "$form" 'any(.[]; (.t | ascii_downcase) == ($form | ascii_downcase))' <<<"$ENTITY_MAP" >/dev/null || \
            ALIAS_SURFACE_MISS+=("$person:$form")
    done < <(jq -r '.[]' <<<"$forms")
done < <(jq -r '(.aliases // {}) | to_entries[] | [.key, (.value | @json)] | @tsv' <<<"$EXPECT_JSON")
if (( ALIAS_SURFACE_SEEN == 0 )); then
    notrun RT002-CANON-ALIAS "nessuna forma alias presente nel testo"
    record RT002-CANON-ALIAS "Alias coverage" NOT_RUN "no alias forms" "expect.aliases"
elif (( ${#ALIAS_SURFACE_MISS[@]} == 0 )); then
    pass RT002-CANON-ALIAS "$ALIAS_SURFACE_SEEN forme agganciate"
    record RT002-CANON-ALIAS "Alias coverage" PASS "$ALIAS_SURFACE_SEEN" "every used alias form is an extraction"
else
    failed RT002-CANON-ALIAS "forme non estratte: ${ALIAS_SURFACE_MISS[*]}"
    record RT002-CANON-ALIAS "Alias coverage" FAIL "${ALIAS_SURFACE_MISS[*]}" "expect.aliases"
fi

# Every declared alias that the text actually uses must resolve to the same
# canonical id as its person. Groups with fewer than two surface forms are not
# measurable here and stay NOT_RUN instead of passing silently.
ALIAS_FAILS=()
ALIAS_RUN=0
while IFS=$'\t' read -r person forms; do
    [[ -z "$person" ]] && continue
    ids=$(canon_group "$forms")
    used=$(jq -r --argjson names "$forms" '[.[] | select(.t as $t | $names | index($t)) | .t] | unique | length' <<<"$ENTITY_MAP")
    (( used >= 2 )) || continue
    ALIAS_RUN=1
    if [[ "$(jq -r 'length' <<<"$ids")" != "1" ]]; then
        ALIAS_FAILS+=("$person -> $ids (forms=$used)")
    fi
done < <(jq -r '(.aliases // {}) | to_entries[] | [.key, (.value | @json)] | @tsv' <<<"$EXPECT_JSON")
if (( ALIAS_RUN == 0 )); then
    notrun RT001-NER-ALIAS "nessun alias multiplo nel testo"
    record RT001-NER-ALIAS "Alias resolution" NOT_RUN "no multi-form person" "expect.aliases"
elif (( ${#ALIAS_FAILS[@]} == 0 )); then
    pass RT001-NER-ALIAS "un id canonico per persona"
    record RT001-NER-ALIAS "Alias resolution" PASS "$(jq -c '.aliases' <<<"$EXPECT_JSON")" "one canonical id per alias group"
else
    failed RT001-NER-ALIAS "${ALIAS_FAILS[*]}"
    record RT001-NER-ALIAS "Alias resolution" FAIL "${ALIAS_FAILS[*]}" "expect.aliases"
fi

if [[ "$EXPECT_NO_PERSON" == "true" ]]; then
    PERSON_IDENTITIES=$(jq -r '
        if ([.segments[]?.insights.entities[]?] | length) > 0 then
            [.segments[]?.insights.entities[]? | select((.type // "" | ascii_upcase) == "PERSON")] | length
        else
            [.entities.persons[]?] | length
        end
    ' "$RESULT_FILE")
    PORTRAITS=$(jq -r '[.segments[].assets.secondary_images[]? | select((.entity // "") != "" and (.asset_id // "") != "")] | length' "$RESULT_FILE")
    if (( PERSON_IDENTITIES == 0 && PORTRAITS == 0 )); then
        pass RT001-NEG-PERSON "0 identità PERSON, 0 ritratti"
        record RT001-NEG-PERSON "Negative case has no person" PASS "persons=0 portraits=0" "expect_no_person"
    else
        failed RT001-NEG-PERSON "persons=$PERSON_IDENTITIES portraits=$PORTRAITS"
        record RT001-NEG-PERSON "Negative case has no person" FAIL "persons=$PERSON_IDENTITIES portraits=$PORTRAITS" "expect_no_person"
    fi
else
    notrun RT001-NEG-PERSON "caso positivo"
    record RT001-NEG-PERSON "Negative case has no person" NOT_RUN "expect_no_person=false" "expect_no_person"
fi

MISSING_DATES=()
while IFS= read -r d; do
    [[ -z "$d" ]] && continue
    grep -Fq "$d" <<<"$NARRATION" || MISSING_DATES+=("$d")
done < <(jq -r '.[]' <<<"$EXPECT_DATES")
if [[ "$(jq -r 'length' <<<"$EXPECT_DATES")" == "0" ]]; then
    notrun RT001-DATES "expect.dates vuoto"
    record RT001-DATES "Editorial dates present" NOT_RUN "" "expect.dates empty"
elif (( ${#MISSING_DATES[@]} == 0 )); then
    pass RT001-DATES "$(jq -r 'join(" ")' <<<"$EXPECT_DATES")"
    record RT001-DATES "Editorial dates present" PASS "$(jq -r 'join(",")' <<<"$EXPECT_DATES")" "narration"
else
    failed RT001-DATES "date mancanti: ${MISSING_DATES[*]}"
    record RT001-DATES "Editorial dates present" FAIL "${MISSING_DATES[*]}" "narration"
fi

# Proper titles are factual content, not style: the model may not paraphrase
# "Per tutta la vita" into "la vita". A title is checked only when the brief
# actually contains it, so a payload without titles reports NOT_RUN.
TITLE_CANDIDATES=("Per tutta la vita" "Felicità" "Ci sarà" "Sharazan" "Dialogo" "Nel sole" "Acqua di mare" "Storia di due innamorati" "Amarci è" "Magic, Oh Magic" "We'll Live It All Again")
TITLES_CHECKED=0
MISSING_TITLES=()
SOURCE_TEXTS=$(jq -r '[.items[]?.script_params.segments[]?.source_text // empty] | join("\n")' "$PAYLOAD" 2>/dev/null || true)
for title in "${TITLE_CANDIDATES[@]}"; do
    grep -Fqi "$title" <<<"$SOURCE_TEXTS" || continue
    TITLES_CHECKED=$((TITLES_CHECKED + 1))
    grep -Fqi "$title" <<<"$NARRATION" || MISSING_TITLES+=("$title")
done
if (( TITLES_CHECKED == 0 )); then
    notrun RT001-TITLE "nessun titolo proprio nel brief"
    record RT001-TITLE "Proper title fidelity" NOT_RUN "no titles in brief" "source_text"
elif (( ${#MISSING_TITLES[@]} == 0 )); then
    pass RT001-TITLE "$TITLES_CHECKED titoli preservati"
    record RT001-TITLE "Proper title fidelity" PASS "$TITLES_CHECKED/$TITLES_CHECKED" "source_text -> narration"
else
    failed RT001-TITLE "titoli persi: ${MISSING_TITLES[*]}"
    record RT001-TITLE "Proper title fidelity" FAIL "${MISSING_TITLES[*]}" "source_text -> narration"
fi

# ── RT-001 / RT-003: images ──────────────────────────────────────────────
IMAGE_ASSETS=$(jq -c '[.segments[].assets.secondary_images[]?]' "$RESULT_FILE")
IMAGE_COUNT=$(jq -r 'length' <<<"$IMAGE_ASSETS")

QUERY_OK=$(jq -r '[.[] | select((.entity // "") != "" and (.query // "") != "") | select((.query | ascii_downcase) as $q | (.entity | ascii_downcase) as $e | $q | contains($e))] | length' <<<"$IMAGE_ASSETS")
if (( IMAGE_COUNT == 0 )); then
    notrun RT001-IMG-QUERY "nessuna immagine nel run da certificare"
    record RT001-IMG-QUERY "Entity image queries" NOT_RUN "0/0" "case without images"
elif (( QUERY_OK == IMAGE_COUNT )); then
    pass RT001-IMG-QUERY "$QUERY_OK/$IMAGE_COUNT"
    record RT001-IMG-QUERY "Entity image queries" PASS "$QUERY_OK/$IMAGE_COUNT" "query contains entity"
else
    failed RT001-IMG-QUERY "$QUERY_OK/$IMAGE_COUNT query pertinenti"
    record RT001-IMG-QUERY "Entity image queries" FAIL "$QUERY_OK/$IMAGE_COUNT" "query must name its entity"
fi

VERIFIED=$(jq -r '[.[] | select((((.verification_status // "") | ascii_downcase) == "verified") or (((.semantic_status // "") | ascii_downcase) == "accepted"))] | length' <<<"$IMAGE_ASSETS")
if (( IMAGE_COUNT == 0 )); then
    notrun RT001-IMG-VERIFIED "nessuna immagine nel run da certificare"
    record RT001-IMG-VERIFIED "Image quality verdict" NOT_RUN "0/0" "case without images"
elif (( VERIFIED == IMAGE_COUNT )); then
    pass RT001-IMG-VERIFIED "$VERIFIED/$IMAGE_COUNT"
    record RT001-IMG-VERIFIED "Image quality verdict" PASS "$VERIFIED/$IMAGE_COUNT" "verified/accepted"
else
    failed RT001-IMG-VERIFIED "$VERIFIED/$IMAGE_COUNT verificati"
    record RT001-IMG-VERIFIED "Image quality verdict" FAIL "$VERIFIED/$IMAGE_COUNT" "verified/accepted"
fi

DECODE_OK=0
DECODE_FAILS=()
i=0
while IFS=$'\t' read -r local_path; do
    i=$((i + 1))
    if [[ -z "$local_path" ]]; then
        DECODE_FAILS+=("#$i:no-local-path")
        continue
    fi
    resolved="$local_path"
    [[ "$resolved" = /* ]] || resolved="$ROOT/$resolved"
    if [[ ! -s "$resolved" ]]; then
        DECODE_FAILS+=("#$i:missing-bytes")
        continue
    fi
    dims=$(ffprobe -v error -select_streams v:0 -show_entries stream=width,height -of csv=p=0 "$resolved" 2>/dev/null | head -1)
    if [[ "$dims" =~ ^[0-9]+,[0-9]+$ ]] && [[ "${dims%%,*}" -gt 0 && "${dims##*,}" -gt 0 ]]; then
        DECODE_OK=$((DECODE_OK + 1))
    else
        DECODE_FAILS+=("#$i:undecodable")
    fi
done < <(jq -r '.[] | .local_path? // empty' <<<"$IMAGE_ASSETS")

if (( IMAGE_COUNT == 0 )); then
    notrun RT001-IMG-BYTES "nessuna immagine nel run da certificare"
    record RT001-IMG-BYTES "Materialized image bytes" NOT_RUN "0/0" "case without images"
elif (( DECODE_OK == IMAGE_COUNT )); then
    pass RT001-IMG-BYTES "$DECODE_OK/$IMAGE_COUNT decodificabili"
    record RT001-IMG-BYTES "Materialized image bytes" PASS "$DECODE_OK/$IMAGE_COUNT" "ffprobe width/height"
else
    failed RT001-IMG-BYTES "$DECODE_OK/$IMAGE_COUNT (${DECODE_FAILS[*]:-})"
    record RT001-IMG-BYTES "Materialized image bytes" FAIL "$DECODE_OK/$IMAGE_COUNT" "${DECODE_FAILS[*]:-}"
fi

ASSETID_OK=$(jq -r '[.[] | select(((.asset_id // "") | test("^([a-f0-9]{64}|entity-image-[0-9]+|person:[a-z0-9-]+)$")) and ((.content_sha256 // "") | test("^[a-fA-F0-9]{64}$")))] | length' <<<"$IMAGE_ASSETS")
if (( IMAGE_COUNT == 0 )); then
    notrun RT001-IMG-ASSETID "nessuna immagine nel run da certificare"
    record RT001-IMG-ASSETID "Stable asset identity" NOT_RUN "0/0" "case without images"
elif (( ASSETID_OK == IMAGE_COUNT )); then
    pass RT001-IMG-ASSETID "$ASSETID_OK/$IMAGE_COUNT"
    record RT001-IMG-ASSETID "Stable asset identity" PASS "$ASSETID_OK/$IMAGE_COUNT" "asset_id + sha256"
else
    BAD_IDS=$(jq -r '[.[] | select(((.asset_id // "") | test("^([a-f0-9]{64}|entity-image-[0-9]+|person:[a-z0-9-]+)$")) | not) | .asset_id] | join(" | ")' <<<"$IMAGE_ASSETS")
    failed RT001-IMG-ASSETID "$ASSETID_OK/$IMAGE_COUNT (asset_id non stabili: $BAD_IDS)"
    record RT001-IMG-ASSETID "Stable asset identity" FAIL "$ASSETID_OK/$IMAGE_COUNT" "$BAD_IDS"
fi

# CAS-first delivery (ticket 10): the canonical storage copy is the contract.
# A Drive URL is required only when the case declares drive_required=true.
CAS_OK=$(jq -r '[.[] | select(((.asset_id // "") != "") and ((.content_sha256 // "") | test("^[a-fA-F0-9]{64}$")))] | length' <<<"$IMAGE_ASSETS")
DRIVE_OK=$(jq -r '[.[] | select(((.drive_link // "") | startswith("http")))] | length' <<<"$IMAGE_ASSETS")
if (( IMAGE_COUNT == 0 )); then
    notrun RT001-IMG-DELIVERY "nessuna immagine nel run"
    record RT001-IMG-DELIVERY "Image delivery contract" NOT_RUN "0 images" "drive_required=$EXPECT_DRIVE_REQUIRED"
elif [[ "$EXPECT_DRIVE_REQUIRED" == "true" ]]; then
    if (( CAS_OK == IMAGE_COUNT && DRIVE_OK == IMAGE_COUNT )); then
        pass RT001-IMG-DELIVERY "CAS $CAS_OK/$IMAGE_COUNT + Drive $DRIVE_OK/$IMAGE_COUNT"
        record RT001-IMG-DELIVERY "Image delivery contract" PASS "cas=$CAS_OK drive=$DRIVE_OK" "drive_required=true"
    else
        failed RT001-IMG-DELIVERY "CAS $CAS_OK/$IMAGE_COUNT Drive $DRIVE_OK/$IMAGE_COUNT (richiesto)"
        record RT001-IMG-DELIVERY "Image delivery contract" FAIL "cas=$CAS_OK drive=$DRIVE_OK" "drive_required=true"
    fi
elif (( CAS_OK == IMAGE_COUNT )); then
    pass RT001-IMG-DELIVERY "CAS $CAS_OK/$IMAGE_COUNT (Drive NOT_REQUIRED)"
    record RT001-IMG-DELIVERY "Image delivery contract" PASS "cas=$CAS_OK drive=$DRIVE_OK" "drive_required=false"
else
    failed RT001-IMG-DELIVERY "CAS $CAS_OK/$IMAGE_COUNT senza sha256"
    record RT001-IMG-DELIVERY "Image delivery contract" FAIL "cas=$CAS_OK" "drive_required=false"
fi

BOUND_PERSONS=$(jq -c '[.[] | select((.asset_id // "") != "") | .entity // empty] | unique' <<<"$IMAGE_ASSETS")
MISSING_BOUND=$(jq -r --argjson bound "$BOUND_PERSONS" '
    [ .[] | . as $want
      | select(($bound | map(ascii_downcase) | index($want | ascii_downcase)) == null)
      | $want ]
' <<<"$EXPECT_BOUND")
if [[ "$(jq -r 'length' <<<"$EXPECT_BOUND")" == "0" ]]; then
    notrun RT001-IMG-MAIN "expect.images.required_persons_bound vuoto"
    record RT001-IMG-MAIN "Required identities bound" NOT_RUN "$BOUND_PERSONS" "no required binding"
elif [[ "$(jq -r 'length' <<<"$MISSING_BOUND")" == "0" ]]; then
    pass RT001-IMG-MAIN "$BOUND_PERSONS"
    record RT001-IMG-MAIN "Required identities bound" PASS "$BOUND_PERSONS" "$(jq -c '.' <<<"$EXPECT_BOUND")"
else
    failed RT001-IMG-MAIN "binding mancante: $MISSING_BOUND"
    record RT001-IMG-MAIN "Required identities bound" FAIL "$MISSING_BOUND" "$(jq -c '.' <<<"$EXPECT_BOUND")"
fi

# ── RT-003: read-only SQL catalog audit ─────────────────────────────────
CATALOG_DB="${CATALOG_DB:-$ROOT/data/media/media.db.sqlite}"
cat > "$OUT_DIR/catalog-query.sql" <<'SQL'
-- RT-003 read-only catalog audit. The spec is written for Postgres; this
-- SQLite schema has no m.file_hash/m.local_path, so content_sha256 and
-- drive_link are read from the materialization row.
SELECT
    e.canonical_name,
    e.canonical_entity_id,
    c.candidate_id,
    c.provider,
    c.status AS candidate_status,
    c.semantic_status,
    c.semantic_score,
    c.technical_score,
    m.status AS materialization_status,
    m.asset_id,
    m.content_sha256,
    m.drive_file_id,
    m.drive_link
FROM entity_image_catalog_entities e
JOIN entity_image_catalog_candidates c
    ON c.canonical_entity_id = e.canonical_entity_id
LEFT JOIN entity_image_catalog_materializations m
    ON m.candidate_id = c.candidate_id
WHERE LOWER(e.canonical_name) LIKE '%bano%'
   OR LOWER(e.canonical_name) LIKE '%carrisi%'
   OR LOWER(e.canonical_name) LIKE '%romina%'
ORDER BY e.canonical_name, c.rank;

-- Catalog-wide publication audit.
SELECT
    COUNT(*) AS materializations,
    SUM(CASE WHEN drive_link <> '' THEN 1 ELSE 0 END) AS with_drive_link,
    SUM(CASE WHEN drive_file_id <> '' THEN 1 ELSE 0 END) AS with_drive_file_id,
    SUM(CASE WHEN drive_link = '' THEN 1 ELSE 0 END) AS without_drive
FROM entity_image_catalog_materializations;
SQL
CATALOG_AUDIT='null'
RT003_SQL_STATUS=NOT_RUN
RT003_SQL_OBSERVED="catalog DB or sqlite3 not available ($CATALOG_DB)"
if command -v sqlite3 >/dev/null 2>&1 && [[ -r "$CATALOG_DB" ]]; then
    if sqlite3 -readonly "$CATALOG_DB" < "$OUT_DIR/catalog-query.sql" > "$OUT_DIR/catalog-query.txt" 2>/dev/null; then
        AUDIT=$(sqlite3 -readonly "$CATALOG_DB" "SELECT COUNT(*), SUM(CASE WHEN drive_link <> '' THEN 1 ELSE 0 END), SUM(CASE WHEN drive_file_id <> '' THEN 1 ELSE 0 END), SUM(CASE WHEN drive_link = '' THEN 1 ELSE 0 END) FROM entity_image_catalog_materializations;" 2>/dev/null || true)
        IFS='|' read -r AUDIT_TOTAL AUDIT_LINK AUDIT_FILEID AUDIT_NODRIVE <<<"$AUDIT"
        AUDIT_TOTAL=${AUDIT_TOTAL:-0}; AUDIT_LINK=${AUDIT_LINK:-0}; AUDIT_FILEID=${AUDIT_FILEID:-0}; AUDIT_NODRIVE=${AUDIT_NODRIVE:-0}
        CATALOG_AUDIT=$(jq -n --argjson total "$AUDIT_TOTAL" --argjson link "$AUDIT_LINK" --argjson file_id "$AUDIT_FILEID" --argjson no_drive "$AUDIT_NODRIVE" '{materializations: $total, with_drive_link: $link, with_drive_file_id: $file_id, without_drive: $no_drive}')
        # RT-003 certifies THIS run's images, not every materialization ever
        # attempted. The catalog is a shared, append-only history: legacy rows
        # from other jobs (offline pins, pre-fix uploads) must not fail a run
        # that persisted its own images correctly. The run-scoped join is also
        # the stronger claim: the exact bytes bound in the result must be
        # addressable in SQL by asset id, sha256 and Drive link/id.
        RUN_SHAS=$(jq -r '[.[] | .content_sha256 // empty | select(test("^[a-fA-F0-9]{64}$")) | ascii_downcase] | unique | .[]' <<<"$IMAGE_ASSETS")
        RUN_IMAGE_COUNT=$(grep -c . <<<"$RUN_SHAS" || true)
        RUN_IMAGE_COUNT=${RUN_IMAGE_COUNT:-0}
        RUN_SQL_LIST=""
        while IFS= read -r sha; do
            [[ -z "$sha" ]] && continue
            RUN_SQL_LIST+="'${sha}',"
        done <<<"$RUN_SHAS"
        RUN_SQL_LIST=${RUN_SQL_LIST%,}
        RUN_MATCHED=0
        # Drive identity is only a contract when the case ASKS for Drive. With
        # upload_to_drive=false the materialization can never carry a drive_link
        # or drive_file_id, so demanding them turned a correct CAS-first run
        # into a FAIL for a promise the payload never made.
        if [[ "$EXPECT_DRIVE_REQUIRED" != "true" ]]; then
            RT003_SQL_STATUS=NOT_RUN
            RT003_SQL_RECORDED=1
            RT003_SQL_OBSERVED="drive non richiesto (expect.images.drive_required=false): run_images non certificabili su Drive"
            record RT003-SQL "Catalog Drive identity" NOT_RUN "$RT003_SQL_OBSERVED" "cas-first case"
            RUN_SQL_LIST=""
        fi
        if [[ -n "$RUN_SQL_LIST" ]]; then
            RUN_MATCHED=$(sqlite3 -readonly "$CATALOG_DB" "SELECT COUNT(DISTINCT m.content_sha256) FROM entity_image_catalog_materializations m WHERE lower(m.content_sha256) IN (${RUN_SQL_LIST}) AND m.asset_id <> '' AND m.drive_link <> '' AND m.drive_file_id <> '';" 2>/dev/null || printf '0')
            RUN_MATCHED=${RUN_MATCHED:-0}
        fi
        if [[ "$RT003_SQL_STATUS" != "NOT_RUN" ]]; then
            RT003_SQL_OBSERVED="run_images=$RUN_MATCHED/$RUN_IMAGE_COUNT global_total=$AUDIT_TOTAL link=$AUDIT_LINK file_id=$AUDIT_FILEID no_drive=$AUDIT_NODRIVE"
        fi
        if [[ "$EXPECT_DRIVE_REQUIRED" != "true" ]]; then
            : # verdict already recorded above
        elif (( RUN_IMAGE_COUNT == 0 )); then
            notrun RT003-SQL "nessuna immagine nel run da certificare"
            record RT003-SQL "Catalog Drive identity" NOT_RUN "$RT003_SQL_OBSERVED" "read-only $CATALOG_DB"
        elif (( RUN_MATCHED == RUN_IMAGE_COUNT )); then
            RT003_SQL_STATUS=PASS
            pass RT003-SQL "$RT003_SQL_OBSERVED"
            record RT003-SQL "Catalog Drive identity" PASS "$RT003_SQL_OBSERVED" "run images persisted with asset id, sha256 and Drive identity"
        else
            RT003_SQL_STATUS=FAIL
            failed RT003-SQL "$RT003_SQL_OBSERVED"
            record RT003-SQL "Catalog Drive identity" FAIL "$RT003_SQL_OBSERVED" "read-only $CATALOG_DB"
        fi
    fi
fi
if [[ "$RT003_SQL_STATUS" == "NOT_RUN" && "${RT003_SQL_RECORDED:-0}" != "1" ]]; then
    notrun RT003-SQL "$RT003_SQL_OBSERVED"
    record RT003-SQL "Catalog Drive identity" NOT_RUN "$CATALOG_AUDIT" "$RT003_SQL_OBSERVED"
fi

# ── RT-001 / RT-007: timing ──────────────────────────────────────────────
TIMELINE_EVENTS=$(jq -r '[.entity_timeline.scenes[].entities[]?] | length' "$RESULT_FILE")
BAD_TIMING=$(jq -r '
    [.entity_timeline.scenes[] as $s | $s.entities[]?
     | select(.local_end_us <= .local_start_us or .audio_end_us <= .audio_start_us or
              .timeline_start_us != $s.timeline_start_us)] | length
' "$RESULT_FILE")
VOICEOVER_MISSING=$(jq -r '[.scenes[]? | select(([.voiceover[]?.id? // empty] | length) == 0)] | length' "$RESULT_FILE")
if (( TIMELINE_EVENTS > 0 && BAD_TIMING == 0 && VOICEOVER_MISSING == 0 )); then
    pass RT001-TIMING "$TIMELINE_EVENTS eventi"
    record RT001-TIMING "Entity timings" PASS "$TIMELINE_EVENTS" "local/absolute ordering and scene voiceover"
else
    failed RT001-TIMING "eventi=$TIMELINE_EVENTS bad=$BAD_TIMING no_voiceover=$VOICEOVER_MISSING"
    record RT001-TIMING "Entity timings" FAIL "$TIMELINE_EVENTS" "bad=$BAD_TIMING missing_voiceover=$VOICEOVER_MISSING"
fi

# ── Contact sheet ────────────────────────────────────────────────────────
if [[ "${NO_CONTACT_SHEET:-0}" != "1" ]]; then
    {
        printf '<!doctype html><meta charset="utf-8"><title>%s — contact sheet</title>\n' "$RUN_ID"
        printf '<style>body{font-family:system-ui,sans-serif;background:#111;color:#eee;padding:24px}table{border-collapse:collapse;width:100%%}td,th{border:1px solid #333;padding:8px;vertical-align:top;font-size:13px}img{max-width:220px;max-height:220px}a{color:#7dd3fc}code{color:#fbbf24}</style>\n'
        printf '<h1>%s — contact sheet</h1><p>job <code>%s</code>, payload <code>%s</code></p>\n' "$RUN_ID" "$JOB_ID" "$(basename "$PAYLOAD")"
        printf '<table><tr><th>#</th><th>immagine</th><th>scena</th><th>entità canonica</th><th>menzione</th><th>query</th><th>provider</th><th>fonte</th><th>verifica tecnica</th><th>verifica semantica</th><th>sha</th><th>selezione</th><th>motivo</th></tr>\n'
        idx=0
        while IFS=$'\t' read -r entity scene query asset_id sha drive local_path status provider source mention selection reason; do
            idx=$((idx + 1))
            thumb=""
            if [[ -n "$local_path" ]]; then
                resolved="$local_path"
                [[ "$resolved" = /* ]] || resolved="$ROOT/$resolved"
                if [[ -s "$resolved" ]]; then
                    mime=$(file --mime-type -b "$resolved" 2>/dev/null || true)
                    case "$mime" in
                        image/png) ext=png ;;
                        image/webp) ext=webp ;;
                        *) ext=jpg ;;
                    esac
                    slug=$(printf '%s' "${entity:-entity}" | tr -cs 'A-Za-z0-9' '-' | sed 's/^-//;s/-$//' | cut -c1-32)
                    name=$(printf '%02d-%s-%s.%s' "$idx" "$slug" "${sha:0:8}" "$ext")
                    cp "$resolved" "$OUT_DIR/images/$name"
                    thumb=$(printf '<img src="images/%s" alt="%s">' "$name" "$entity")
                fi
            fi
            drive_cell="-"
            [[ "$drive" == http* ]] && drive_cell=$(printf '<a href="%s">Drive</a>' "$drive")
            printf '<tr><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td><code>%s</code></td><td>%s</td><td>%s</td></tr>\n' \
                "$idx" "$thumb" "$scene" "$entity" "$mention" "$query" "$provider" "$source" \
                "$status" "$status" "$sha" "$selection" "$reason"
            if [[ "$drive" == http* ]]; then printf '<tr><td></td><td colspan="12">Drive: %s</td></tr>\n' "$drive_cell"; fi
        done < <(jq -r '.[] | [
            (.entity // "" | if . == "" then "-" else . end),
            (.scene_id // .segment_id // "" | if . == "" then "-" else . end),
            (.query // "" | if . == "" then "-" else . end),
            (.asset_id // "" | if . == "" then "-" else . end),
            (.content_sha256 // "" | if . == "" then "-" else . end),
            (.drive_link // "" | if . == "" then "-" else . end),
            (.local_path // "" | if . == "" then "-" else . end),
            (.verification_status // .semantic_status // "" | if . == "" then "-" else . end),
            (.provider // "" | if . == "" then "-" else . end),
            (.source // .source_kind // .origin // "" | if . == "" then "-" else . end),
            (.entity_mention // .mention // .resolution_basis // "" | if . == "" then "-" else . end),
            (.selection // .selection_reason // .rank // "" | if . == "" then "-" else . end),
            (.resolution_basis // .exclusion_reason // .reason // .dropped_reason // "" | if . == "" then "-" else . end)
        ] | @tsv' <<<"$IMAGE_ASSETS")
        printf '</table>\n'
    } > "$SHEET"
fi

# ── RT-004: warm reuse (optional second run) ─────────────────────────────
WARM_JSON='null'
if (( WARM == 1 )); then
    WARM_RUN_ID="${RUN_ID}-warm"
    WARM_PAYLOAD="$OUT_DIR/payload-warm.json"
    make_payload "$WARM_PAYLOAD" "$WARM_RUN_ID" false
    if ! submit_and_wait "$WARM_PAYLOAD" "$OUT_DIR/job-id-warm.txt"; then
        failed RT004-REUSE "secondo run non completato"
        record RT004-REUSE "Warm catalog reuse" FAIL "warm run failed" "$OUT_DIR"
    else
        WARM_JOB_ID=$(cat "$OUT_DIR/job-id-warm.txt")
        WARM_FULL="$OUT_DIR/full-payload-warm.json"
        WARM_RESULT="$OUT_DIR/result-warm.json"
        extract_result "$WARM_FULL" "$WARM_RESULT" || true
        WARM_IMAGES=$(jq -c '[.segments[].assets.secondary_images[]?]' "$WARM_RESULT" 2>/dev/null || printf '[]')
        SHA_A=$(jq -r '[.[] | .content_sha256 // empty] | unique | sort | join(",")' <<<"$IMAGE_ASSETS")
        SHA_B=$(jq -r '[.[] | .content_sha256 // empty] | unique | sort | join(",")' <<<"$WARM_IMAGES")
        SHA_B_COUNT=$(jq -r '[.[] | .content_sha256 // empty] | unique | length' <<<"$WARM_IMAGES")
        SHARED=$(jq -r --arg a "$SHA_A" --arg b "$SHA_B" '
            ($a | split(",") | map(select(. != ""))) as $x
            | ($b | split(",") | map(select(. != ""))) as $y
            | [$x[] | select(. as $s | $y | index($s))] | length
        ' -n)
        NEW_ASSETS=$(( SHA_B_COUNT - SHARED ))
        HITS=$(jq -r '[.segments[]?.cache.internet_images // empty | select(test("^HIT"))] | length' "$WARM_RESULT" 2>/dev/null || printf '0')
        SEARCHES=$(jq -r '[.segments[]?.cache.internet_images_provider_searches // 0] | add // 0' "$WARM_RESULT" 2>/dev/null || printf '0')
        # internet_images_new_uploads counts finalized candidates, not selected
        # images. Record it as a metric, but never use it alone to call a run
        # a duplicate upload: identical Drive links are the actual proof.
        UPLOADS=$(jq -r '[.segments[]?.cache.internet_images_new_uploads // 0] | max // 0' "$WARM_RESULT" 2>/dev/null || printf '0')
        DRIVE_MISMATCH=$(jq -n --argjson a "$IMAGE_ASSETS" --argjson b "$WARM_IMAGES" '
            ($a | map(select((.content_sha256 // "") != "")) | unique_by(.content_sha256)
                | map({key: .content_sha256, value: (.drive_link // "")}) | from_entries) as $da
            | ($b | map(select((.content_sha256 // "") != "")) | unique_by(.content_sha256)
                | map({key: .content_sha256, value: (.drive_link // "")}) | from_entries) as $db
            | [$db | to_entries[] | select(($da[.key] // "") != .value)] | length
        ')
        WARM_JSON=$(jq -n --arg job "$WARM_JOB_ID" --argjson shared "${SHARED:-0}" \
            --argjson new_assets "${NEW_ASSETS:-0}" --argjson total "${SHA_B_COUNT:-0}" \
            --argjson hits "${HITS:-0}" --argjson searches "${SEARCHES:-0}" --argjson uploads "${UPLOADS:-0}" \
            --argjson drive_mismatch "${DRIVE_MISMATCH:-0}" \
            '{job_id: $job, shared_assets: $shared, new_assets: $new_assets, total_assets: $total,
              cache_hits: $hits, provider_searches: $searches, candidate_upload_counter: $uploads,
              drive_link_mismatches: $drive_mismatch}')
        # The warm narration is regenerated, so the catalog may legitimately
        # select another already-published portrait for an entity. What must
        # hold is that nothing was discovered or uploaded again: zero provider
        # searches, zero new publications (the counter now excludes
        # content-addressed reuses) and no second Drive link for the same bytes.
        if [[ "$WARM_JOB_ID" != "$JOB_ID" ]] && (( SHA_B_COUNT >= 1 && SEARCHES == 0 && DRIVE_MISMATCH == 0 && UPLOADS == 0 )); then
            pass RT004-REUSE "shared=$SHARED/$SHA_B_COUNT new=$NEW_ASSETS searches=$SEARCHES uploads=$UPLOADS drive_mismatch=$DRIVE_MISMATCH"
            record RT004-REUSE "Warm catalog reuse" PASS "$WARM_JSON" "catalog-only: no search, no new upload, no duplicate Drive link"
        else
            failed RT004-REUSE "shared=$SHARED/$SHA_B_COUNT new=$NEW_ASSETS searches=$SEARCHES uploads=$UPLOADS drive_mismatch=$DRIVE_MISMATCH"
            record RT004-REUSE "Warm catalog reuse" FAIL "$WARM_JSON" "expected catalog-only reuse: zero searches, zero new uploads, no duplicate Drive link"
        fi
        if (( UPLOADS == 0 )); then
            pass RT004-UPLOAD-METRIC "counter=0"
            record RT004-UPLOAD-METRIC "New-upload metric" PASS "0" "counter agrees with Drive links"
        else
            failed RT004-UPLOAD-METRIC "counter=$UPLOADS con new_assets=$NEW_ASSETS e drive_mismatch=$DRIVE_MISMATCH"
            record RT004-UPLOAD-METRIC "New-upload metric" FAIL "counter=$UPLOADS" "warm run published new bytes instead of reusing the catalog"
        fi
    fi
else
    notrun RT004-REUSE "richiede --warm"
    record RT004-REUSE "Warm catalog reuse" NOT_RUN "not requested" "run with --warm"
fi

# ── Report ───────────────────────────────────────────────────────────────
GIT_SHA=$(git -C "$ROOT" rev-parse HEAD 2>/dev/null || printf 'unknown')
PAYLOAD_SHA=$(sha256sum "$PAYLOAD" | awk '{print $1}')
CHECKS_JSON=$(jq -s '.' "$CHECKS_FILE")
PASSES=$(jq -r '[.[] | select(.status == "PASS")] | length' <<<"$CHECKS_JSON")
FAILS=$(jq -r '[.[] | select(.status == "FAIL")] | length' <<<"$CHECKS_JSON")
NOTRUNS=$(jq -r '[.[] | select(.status == "NOT_RUN")] | length' <<<"$CHECKS_JSON")

RT001_STATUS=$(jq -r 'if ([.[] | select(.id | startswith("RT001-")) | select(.status == "FAIL")] | length) > 0 then "FAIL" else "PASS" end' <<<"$CHECKS_JSON")
RT002_STATUS=$(jq -r '[.[] | select(.id == "RT002-CANON-ALIAS") | .status][0] // "NOT_RUN"' <<<"$CHECKS_JSON")
RT003_STATUS=$(jq -r 'if ([.[] | select(.id == "RT001-IMG-ASSETID" or .id == "RT001-IMG-BYTES" or .id == "RT001-IMG-DRIVE" or .id == "RT003-SQL") | select(.status == "FAIL")] | length) > 0 then "FAIL" elif ([.[] | select(.id == "RT003-SQL") | .status][0] // "") == "NOT_RUN" then "NOT_RUN" else "PASS" end' <<<"$CHECKS_JSON")
RT004_STATUS=$(jq -r '[.[] | select(.id == "RT004-REUSE") | .status][0] // "NOT_RUN"' <<<"$CHECKS_JSON")
RT007_STATUS=$(jq -r '[.[] | select(.id == "RT001-TIMING") | .status][0] // "NOT_RUN"' <<<"$CHECKS_JSON")

SUITE_JSON=$(jq -n \
    --arg rt001 "$RT001_STATUS" --arg rt002 "$RT002_STATUS" --arg rt003 "$RT003_STATUS" \
    --arg rt004 "$RT004_STATUS" --arg rt007 "$RT007_STATUS" '
    [
      {test: "RT-001", objective: "Editorial pipeline E2E: 5 scenes, words, language, persistence, entities, images, Drive, timing", status: $rt001, evidence: "checks RT001-*"},
      {test: "RT-002", objective: "NER and canonical identities (Al Bano / Albano Carrisi, Romina, Ylenia)", status: $rt002, evidence: "RT002-CANON-ALIAS"},
      {test: "RT-003", objective: "Image indexing and persistence (asset ID, bytes, Drive, SQL catalog)", status: $rt003, evidence: "RT001-IMG-ASSETID / BYTES / DRIVE + RT003-SQL + catalog-query.sql"},
      {test: "RT-004", objective: "Second job and cache/dedup reuse", status: $rt004, evidence: "RT004-REUSE + RT004-UPLOAD-METRIC"},
      {test: "RT-005", objective: "Semantic relevance of images (contact-sheet visual review; dedicated fixture not run)", status: "NOT_RUN", evidence: "contact-sheet.html is a review artifact, not the ambiguous-names fixture"},
      {test: "RT-006", objective: "Entity images vs contextual images", status: "NOT_RUN", evidence: "no dedicated payload"},
      {test: "RT-007", objective: "Entity mention timing against scene voiceover", status: $rt007, evidence: "RT001-TIMING"},
      {test: "RT-008", objective: "Retry, restart and recovery under injected failures", status: "NOT_RUN", evidence: "requires an isolated fault-injection worker"},
      {test: "RT-009", objective: "Concurrency benchmark 1 / 2 / 3", status: "NOT_RUN", evidence: "requires three runs per configuration"},
      {test: "RT-010", objective: "Cumulative cross-group overlays", status: "NOT_RUN", evidence: "blocked on certified timing/assets"},
      {test: "RT-011", objective: "Final render and assembly", status: "NOT_RUN", evidence: "out of scope of this editorial-only run"}
    ]')

jq -n \
    --arg schema "pipelinegen.editorial_runtime_certification.v1" \
    --arg lab "$LABEL" --arg run "$RUN_ID" --arg job "$JOB_ID" \
    --arg git "$GIT_SHA" --arg payload "$PAYLOAD" --arg sha "$PAYLOAD_SHA" \
    --argjson scenes "$EXPECTED_SCENES" \
    --argjson words "$WORDS_JSON" --argjson total "$TOTAL_WORDS" \
    --argjson checks "$CHECKS_JSON" --argjson suite "$SUITE_JSON" --argjson audit "$CATALOG_AUDIT" --argjson warm "$WARM_JSON" \
    --argjson pass "$PASSES" --argjson fail "$FAILS" --argjson notrun "$NOTRUNS" \
    '{schema: $schema, test: "RT-001", "label": $lab, run_id: $run, job_id: $job,
      repo_git_sha: $git, payload: $payload, payload_sha256: $sha,
      expected_scenes: $scenes, words_per_scene: $words, total_words: $total,
      checks: $checks, suite: $suite, catalog_audit: $audit, warm_reuse: $warm,
      summary: {pass: $pass, fail: $fail, not_run: $notrun}}' > "$REPORT"

{
    printf '# Runtime editorial certification — %s\n\n' "$LABEL"
    printf -- '- run: `%s`\n- job: `%s`\n- repo: `%s`\n- payload: `%s` (`%s`)\n' \
        "$RUN_ID" "$JOB_ID" "$GIT_SHA" "$(basename "$PAYLOAD")" "${PAYLOAD_SHA:0:16}"
    printf -- '- scene: %s, parole per scena: `%s`, totale: **%s**\n\n' "$EXPECTED_SCENES" "$WORDS_JSON" "$TOTAL_WORDS"
    printf '## Checklist\n\n| ID | Verifica | Esito | Osservato |\n|---|---|---|---|\n'
    jq -r '.[] | "| \(.id) | \(.name) | **\(.status)** | \(.observed | gsub("\\n"; " ") | gsub("\\|"; "/")) |"' <<<"$CHECKS_JSON"
    printf '\n## Sintesi\n\n- PASS: %s\n- FAIL: %s\n- NOT_RUN: %s\n\n' "$PASSES" "$FAILS" "$NOTRUNS"
    printf '## Suite RT-001…RT-011\n\n| Test | Obiettivo | Esito | Evidenza |\n|---|---|---|---|\n'
    jq -r '.[] | "| \(.test) | \(.objective) | **\(.status)** | \(.evidence) |"' <<<"$SUITE_JSON"
    printf '\nRT-003 SQL audit: %s (read-only `%s`; see `catalog-query.sql` and `catalog-query.txt`).\n' "$(jq -r 'to_entries | map("\(.key)=\(.value)") | join(" ")' <<<"$CATALOG_AUDIT")" "$CATALOG_DB"
    printf 'RT-005 is a contact-sheet visual review, not the dedicated ambiguous-names fixture.\n\n'
    printf '## Evidenze\n\n- `full.json`, `result.json`, `script-%s.json`\n- `contact-sheet.html` e `images/`\n- `report.json`\n' "$SCRIPT_ID"
} > "$REPORT_MD"

# ── Declarative media matrix (ticket 10, Passo F) ───────────────────────
# The combinations are executed one session at a time. A declared but
# unexecuted combination is NOT_RUN, never PASS.
if [[ -n "$MATRIX_FILE" ]]; then
    MATRIX_LEN=$(jq -r 'length' "$MATRIX_FILE")
    MATRIX_JSON='[]'
    for ((mi = 0; mi < MATRIX_LEN; mi++)); do
        combo=$(jq -c ".[$mi]" "$MATRIX_FILE")
        mode=$(jq -r '.media_plan.mode // .mode // "?"' <<<"$combo")
        scope=$(jq -r '.scope // "?"' <<<"$combo")
        required=$(jq -r '.required // "?"' <<<"$combo")
        id="RT001-MATRIX-${mode}-${scope}-${required}"
        notrun "$id" "combinazione dichiarata, non eseguita"
        record "$id" "media_mode=$mode scope=$scope required=$required" NOT_RUN "not executed in this session" "$MATRIX_FILE"
        MATRIX_JSON=$(jq -c --arg id "$id" --arg mode "$mode" --arg scope "$scope" --arg req "$required" \
            '. + [{id: $id, mode: $mode, scope: $scope, required: $req, status: "NOT_RUN"}]' <<<"$MATRIX_JSON")
    done
    printf '%s\n' "$MATRIX_JSON" > "$OUT_DIR/matrix.json"
fi

printf '\n%s===== RIEPILOGO =====%s\n' "$CYAN" "$RESET"
printf '  run      : %s\n  job      : %s\n  scene    : %s  parole: %s  totale: %s\n' \
    "$RUN_ID" "$JOB_ID" "$EXPECTED_SCENES" "$WORDS_JSON" "$TOTAL_WORDS"
printf '  PASS %s | FAIL %s | NOT_RUN %s\n' "$PASSES" "$FAILS" "$NOTRUNS"
printf '  report   : %s\n  markdown : %s\n  sheet    : %s\n' "$REPORT" "$REPORT_MD" "$SHEET"

if (( FAILS > 0 )); then
    printf '\n%sFAIL%s — %s check fallite\n' "$RED" "$RESET" "$FAILS" >&2
    exit 1
fi
if (( NOTRUNS > 0 )); then
    printf '\n%sNOT_RUN%s — %s check non eseguite: un NOT_RUN non è PASS\n' "$YELLOW" "$RESET" "$NOTRUNS" >&2
    exit 3
fi
printf '\n%sPASS%s — nessuna check fallita, nessuna non eseguita\n' "$GREEN" "$RESET"
