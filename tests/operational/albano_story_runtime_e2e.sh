#!/usr/bin/env bash
# tests/operational/albano_story_runtime_e2e.sh — live runtime E2E for the
# 5-scene Al Bano / Romina Power story.
#
# What it certifies, in one job:
#   1. the generated narration has exactly the requested scenes and every
#      scene stays inside the requested word window (400..700 by default);
#   2. the text is Italian and names both protagonists;
#   3. entity extraction found the PERSON surface (entities + entity_timeline);
#   4. the entity-image lane ran: the durable catalog was consulted, a verified
#      asset was selected, materialized (CAS or Drive) and bound;
#   5. the per-segment asset record carries asset_id + content_sha256 and a
#      durable locator, and that local CAS file is non-empty on this host;
#   6. the sealed overlay plan carries at least one image item with an
#      asset_ref (the image is actually scheduled, not only catalogued);
#   7. the script was persisted (script_id > 0).
#
# The canonical ops payload
# (ops/jobs/albano_romina_power_20261204/story-5scene.generate.json) deliberately
# runs with internet_images=disabled, so its recorded job never fetched an
# unverified image. This test derives its payload from that file and enables the
# entity-image lane; it does not edit the ops payload.
#
# Usage:
#   bash tests/operational/albano_story_runtime_e2e.sh           # 5 scenes
#   bash tests/operational/albano_story_runtime_e2e.sh --smoke   # 1 scene
#   bash tests/operational/albano_story_runtime_e2e.sh --dry     # plan only
#
# Word window:
#   full  (default) : target 650, window 400..700 per scene
#   --smoke         : target 200, window 120..220 per scene
#   TARGET_WORDS / MIN_WORDS / MAX_WORDS override either default.
#
# Environment (see tests/operational/lib/common.sh for the full list):
#   API_BASE=127.0.0.1:8000   live PipelineGen
#   TOKEN_FILE=...            canonical credential file, or run under
#                             scripts/with-velox-auth (which exports the token)
#   MODEL=...                 override the payload model (default gemma4:e4b)
#   FORCE_REFRESH=true        cold run: distrust the catalog materializations
#                             and re-acquire the bytes (default false = warm,
#                             proves the durable catalog is actually reused)
#   SMOKE_TIMEOUT_SECONDS     overall wall clock (default 3000 full / 1500 smoke)
#   SMOKE_POLL_TIMEOUT_SECONDS default 2400 full / 900 smoke
#
# The live semantic gate (payloadcheck.segmentBudgetFindings, ticket 47) refuses
# a segment target above the 220-word comfort ceiling while the model is a
# small local gemma4:e2b/e4b, and it is enforced by BOTH /api/script/preflight
# and /api/script/generate. That is why full mode reports the 400..700 window as
# a blocked prerequisite (exit 2) on a host that only ships gemma4 — install a
# larger model and pass MODEL=... to run it. --smoke stays inside the ceiling
# and certifies the same scene/entity/image/persistence mechanics today.
#
# Exit codes follow tests/operational/lib/common.sh:
#   0 every assertion passed | 1 at least one failed | 2 setup error or blocked
#   prerequisite | 124 timeout.

set -Eeuo pipefail

DIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
ROOT=$(cd "$DIR/../.." && pwd)

SMOKE_MODE=0
ARGS=()
for arg in "$@"; do
    case "$arg" in
        --smoke) SMOKE_MODE=1 ;;
        *) ARGS+=("$arg") ;;
    esac
done
if (( ${#ARGS[@]} > 0 )); then
    set -- "${ARGS[@]}"
else
    set --
fi

BASE_PAYLOAD="$ROOT/ops/jobs/albano_romina_power_20261204/story-5scene.generate.json"
if [[ ! -r "$BASE_PAYLOAD" ]]; then
    printf 'setup error: payload della storia non leggibile: %s\n' "$BASE_PAYLOAD" >&2
    exit 2
fi

if (( SMOKE_MODE == 1 )); then
    EXPECTED_SCENES=1
    TARGET_WORDS="${TARGET_WORDS:-200}"
    MIN_WORDS="${MIN_WORDS:-120}"
    MAX_WORDS="${MAX_WORDS:-220}"
    SMOKE_TIMEOUT_SECONDS="${SMOKE_TIMEOUT_SECONDS:-1500}"
    SMOKE_POLL_TIMEOUT_SECONDS="${SMOKE_POLL_TIMEOUT_SECONDS:-900}"
else
    EXPECTED_SCENES=5
    TARGET_WORDS="${TARGET_WORDS:-650}"
    MIN_WORDS="${MIN_WORDS:-400}"
    MAX_WORDS="${MAX_WORDS:-700}"
    SMOKE_TIMEOUT_SECONDS="${SMOKE_TIMEOUT_SECONDS:-3000}"
    SMOKE_POLL_TIMEOUT_SECONDS="${SMOKE_POLL_TIMEOUT_SECONDS:-2400}"
fi
for n in "$TARGET_WORDS" "$MIN_WORDS" "$MAX_WORDS"; do
    if [[ ! "$n" =~ ^[0-9]+$ ]] || (( n < 1 )); then
        printf 'setup error: word budget non numerico (%s)\n' "$n" >&2
        exit 2
    fi
done
if (( MIN_WORDS > TARGET_WORDS || MAX_WORDS < TARGET_WORDS )); then
    printf 'setup error: finestra parole incoerente (min=%s target=%s max=%s)\n' \
        "$MIN_WORDS" "$TARGET_WORDS" "$MAX_WORDS" >&2
    exit 2
fi
export SMOKE_TIMEOUT_SECONDS SMOKE_POLL_TIMEOUT_SECONDS
export SMOKE_HTTP_TIMEOUT_SECONDS="${SMOKE_HTTP_TIMEOUT_SECONDS:-30}"
# The operational README documents this file as the canonical token source;
# common.sh has no default of its own. An unreadable file is not fatal: the
# library falls back to an exported VELOX_ADMIN_TOKEN. Requiring the path from
# the environment keeps the credential-file read inside scripts/with-velox-auth.
if [[ -z "${VELOX_ADMIN_TOKEN:-}" ]]; then
    : "${TOKEN_FILE:?set TOKEN_FILE or run under scripts/with-velox-auth}"
fi
export TOKEN_FILE

# shellcheck disable=SC1091
source "$DIR/lib/common.sh"
smoke_require curl jq

if [[ "${HELP_REQUESTED:-0}" == "1" ]]; then
    sed -n '1,50p' "${BASH_SOURCE[0]}"
    exit 0
fi

FORCE_REFRESH="${FORCE_REFRESH:-false}"
case "$FORCE_REFRESH" in
    true|false) ;;
    *) printf 'setup error: FORCE_REFRESH deve essere true o false\n' >&2; exit 2 ;;
esac

RUN_ID="albano-story-runtime-$(date -u +%Y%m%dT%H%M%SZ)-${RANDOM}"
OUT_DIR="${RESULTS_DIR:-$DIR/results/albano-story-runtime}/$RUN_ID"
mkdir -p "$OUT_DIR"
chmod 700 "$OUT_DIR"

PAYLOAD="$OUT_DIR/payload.json"
FULL="$OUT_DIR/full.json"
RESULT_FILE="$OUT_DIR/result.json"
SUMMARY="$OUT_DIR/summary.json"

# Derive the test payload from the canonical 5-scene ops payload:
#   - unique item id/correlation so a new job (and a new content fingerprint)
#     is produced even with a warm content cache;
#   - the entity-image lane enabled and bound to PERSON, with a durable Drive
#     copy (entity_images.upload_to_drive). The semantic plan hands RenderingGen
#     a drive_file_id, and the prefetch bridge cannot use the producer-only CAS
#     path: without Drive it falls back to the provider URL and the run fails
#     with HTTP 403. This mirrors person_overlay_drive_e2e.sh;
#   - an explicit max_words ceiling so each scene is asserted against the
#     requested window instead of merely hoping for it.
jq --arg run "$RUN_ID" \
   --argjson smoke "$SMOKE_MODE" \
   --argjson force "$FORCE_REFRESH" \
   --argjson target "$TARGET_WORDS" \
   --argjson minw "$MIN_WORDS" \
   --argjson maxw "$MAX_WORDS" \
   --arg model "${MODEL:-}" '
    .correlation_id = $run
    | .force_refresh = $force
    | .items[0].id = ("albano-romina-story-runtime-" + $run)
    | (if $model != "" then .items[0].model = $model else . end)
    | .items[0].media_plan.provider_policy.internet_images = "enabled"
    | .items[0].media_plan.extraction.entity_images = {
        enabled: true,
        required: false,
        entity_types: ["PERSON"],
        max_per_entity: 1,
        upload_to_drive: true
      }
    | .items[0].media_plan.materialization = {
        mode: "selected",
        upload_to_drive: true,
        wait_for_ready: true
      }
    | if $smoke == 1 then
        .items[0].title = (.items[0].title + " (smoke 1 scena)")
        | .items[0].script_params.segments = [.items[0].script_params.segments[0]]
      else . end
    | .items[0].script_params.target_words =
        ($target * (.items[0].script_params.segments | length))
    | .items[0].script_params.min_words = $minw
    | .items[0].script_params.segments |= map(
        .target_words = $target | .min_words = $minw | .max_words = $maxw
      )
' "$BASE_PAYLOAD" > "$PAYLOAD"

FAILURES=0

pass() { printf '%sPASS%s  %s\n' "$GREEN" "$RESET" "$1"; }

fail() {
    printf '%sFAIL%s  %s\n' "$RED" "$RESET" "$1" >&2
    FAILURES=$((FAILURES + 1))
}

if [[ "$DRY_RUN" == "1" ]]; then
    printf '%sDRY RUN%s — payload scritto in %s\n' "$CYAN" "$RESET" "$PAYLOAD"
    printf '  modalità      : %s\n' "$( (( SMOKE_MODE == 1 )) && echo 'smoke (1 scena)' || echo 'full (5 scene)' )"
    printf '  scene attese  : %s (target %s, finestra %s..%s parole)\n' \
        "$EXPECTED_SCENES" "$TARGET_WORDS" "$MIN_WORDS" "$MAX_WORDS"
    printf '  modello       : %s\n' "$(jq -r '.items[0].model // "default server"' "$PAYLOAD")"
    printf '  API base      : http://%s\n' "$SMOKE_API_BASE"
    printf '  force refresh : %s\n' "$FORCE_REFRESH"
    printf '  corsia immagini: internet_images=enabled, entity_images=PERSON\n'
    exit 0
fi

# ── Semantic preflight ───────────────────────────────────────────────────
# /generate enforces the same budget gate as /preflight on today's build. Call
# preflight first so a small-model ceiling is reported as a blocked prerequisite
# (exit 2) instead of a blind 422 that looks like a scene/image failure.
printf '%sPOST%s /api/script/preflight\n' "$CYAN" "$RESET"
smoke_curl POST "/api/script/preflight" --data-binary "@$PAYLOAD" >/dev/null
cp "$SMOKE_LAST_BODY" "$OUT_DIR/preflight.json"
if [[ "$SMOKE_LAST_HTTP" != "200" ]] || ! jq -e '.ok == true' "$SMOKE_LAST_BODY" >/dev/null 2>&1; then
    PREFLIGHT_ERRORS=$(jq -r '[(.errors // .error.extra.errors // [])[]?] | join("; ")' "$SMOKE_LAST_BODY" 2>/dev/null || true)
    if grep -Eq 'SEGMENT_TARGET_TOO_LARGE|SEGMENT_BOUNDS_TOO_TIGHT' <<<"$PREFLIGHT_ERRORS"; then
        printf '%sPREREQUISITO BLOCCANTE%s  il modello del payload non sostiene %s parole/scena.\n' \
            "$YELLOW" "$RESET" "$TARGET_WORDS" >&2
        printf '  gate: %s\n' "$PREFLIGHT_ERRORS" >&2
        printf '  Il tetto di comfort e 220 parole/segmento per i modelli locali gemma4:e2b/e4b.\n' >&2
        printf '  Opzioni: installa un modello piu grande e passa MODEL=..., oppure esegui --smoke\n' >&2
        printf '  (target 200, finestra 120..220) per certificare scene/entita/immagini ora.\n' >&2
        exit 2
    fi
    smoke_echo_safe "$(cat "$SMOKE_LAST_BODY")" >&2
    printf '%sFAIL%s  preflight HTTP %s\n' "$RED" "$RESET" "$SMOKE_LAST_HTTP" >&2
    exit 2
fi
pass "preflight semantico"

# check LABEL JQ_EXPR — evaluate a jq predicate against the extracted result.
check() {
    local label="$1" expr="$2"
    if jq -e "$expr" "$RESULT_FILE" >/dev/null 2>&1; then
        pass "$label"
    else
        fail "$label"
    fi
}

# check_ge LABEL JQ_EXPR MIN — numeric lower bound, with the observed value in
# the failure line so a regression names its number.
check_ge() {
    local label="$1" expr="$2" min="$3" value
    value=$(jq -r "$expr" "$RESULT_FILE" 2>/dev/null || printf '0')
    if [[ "$value" =~ ^[0-9]+$ ]] && (( value >= min )); then
        pass "$label ($value)"
    else
        fail "$label (atteso >= $min, osservato $value)"
    fi
}

# Every word-count filter starts from this jq definition. The live result
# stores narration per language (`{"it": "..."}`); older result revisions
# store a plain string. Both are read without guessing the key order.
SCENE_TEXT_DEF='def scene_text: .text | if type == "object" then (.["it"] // (to_entries[0].value // "")) else (. // "") end;'

printf '%sPOST%s /api/script/generate — run=%s\n' "$CYAN" "$RESET" "$RUN_ID"
export SMOKE_IDEMPOTENCY_KEY="$RUN_ID"
smoke_curl POST "/api/script/generate" --data-binary "@$PAYLOAD" >/dev/null
unset SMOKE_IDEMPOTENCY_KEY
cp "$SMOKE_LAST_BODY" "$OUT_DIR/submit.json"

if [[ "$SMOKE_LAST_HTTP" != "200" && "$SMOKE_LAST_HTTP" != "202" ]]; then
    smoke_echo_safe "$(cat "$SMOKE_LAST_BODY")" >&2
    printf '%sFAIL%s  submit HTTP %s\n' "$RED" "$RESET" "$SMOKE_LAST_HTTP" >&2
    exit 1
fi

JOB_ID=$(jq -r '.job_id // .id // .job.id // empty' "$SMOKE_LAST_BODY")
if [[ -z "$JOB_ID" || "$JOB_ID" == "null" ]]; then
    smoke_echo_safe "$(cat "$SMOKE_LAST_BODY")" >&2
    printf '%sFAIL%s  risposta di submit senza job_id\n' "$RED" "$RESET" >&2
    exit 1
fi
printf '  job: %s\n' "$JOB_ID"

if ! smoke_poll_terminal "$JOB_ID"; then
    cp "$SMOKE_LAST_BODY" "$OUT_DIR/status.json"
    smoke_echo_safe "$(cat "$SMOKE_LAST_BODY")" >&2
    printf '%sFAIL%s  polling del job fallito o HTTP %s\n' "$RED" "$RESET" "$SMOKE_LAST_HTTP" >&2
    exit 1
fi
cp "$SMOKE_LAST_BODY" "$OUT_DIR/status.json"

STATUS=$(printf '%s' "${SMOKE_LAST_STATUS:-}" | tr '[:upper:]' '[:lower:]')
if [[ "$STATUS" != "succeeded" && "$STATUS" != "completed" ]]; then
    smoke_echo_safe "$(cat "$OUT_DIR/status.json")" >&2
    printf '%sFAIL%s  job terminato con stato %s\n' "$RED" "$RESET" "${SMOKE_LAST_STATUS:-unknown}" >&2
    exit 1
fi
pass "job terminale: $STATUS"

smoke_curl GET "/api/jobs/${JOB_ID}/full" >/dev/null
cp "$SMOKE_LAST_BODY" "$FULL"
if [[ "$SMOKE_LAST_HTTP" != "200" ]]; then
    printf '%sFAIL%s  GET /api/jobs/%s/full HTTP %s\n' "$RED" "$RESET" "$JOB_ID" "$SMOKE_LAST_HTTP" >&2
    exit 1
fi

jq -c '.result.data.result // .result.result // .result.data.items[0].result // .result.items[0].result // .result // empty' \
    "$FULL" > "$RESULT_FILE"
if [[ ! -s "$RESULT_FILE" ]] || jq -e 'type == "null" or length == 0' "$RESULT_FILE" >/dev/null 2>&1; then
    printf '%sFAIL%s  risultato di generazione assente in /full\n' "$RED" "$RESET" >&2
    exit 1
fi

# ── 1. Scene creation + word window ──────────────────────────────────────
SCENES=$(jq -r '(.scenes // []) | length' "$RESULT_FILE")
if [[ "$SCENES" == "$EXPECTED_SCENES" ]]; then
    pass "scene create: $SCENES/$EXPECTED_SCENES"
else
    fail "scene create: attese $EXPECTED_SCENES, osservate $SCENES"
fi

while IFS=$'\t' read -r scene_id words; do
    [[ -n "$scene_id" ]] || continue
    if (( words >= MIN_WORDS && words <= MAX_WORDS )); then
        pass "scena $scene_id: $words parole ($MIN_WORDS..$MAX_WORDS)"
    else
        fail "scena $scene_id: $words parole fuori dalla finestra $MIN_WORDS..$MAX_WORDS"
    fi
done < <(jq -r "$SCENE_TEXT_DEF"'
    .scenes[]? | [.id, ((scene_text) | [scan("[^\\s]+")] | length)] | @tsv
' "$RESULT_FILE" 2>/dev/null)

TOTAL_WORDS=$(jq -r "$SCENE_TEXT_DEF"'
    [.scenes[]? | ((scene_text) | [scan("[^\\s]+")] | length)] | add // 0
' "$RESULT_FILE")
check_ge "narrazione totale" '.scenes // [] | map(.text | if type=="object" then (.["it"] // (to_entries[0].value // "")) else (. // "") end) | map([scan("[^\\s]+")] | length) | add // 0' "$((MIN_WORDS * EXPECTED_SCENES))"

NARRATION=$(jq -r "$SCENE_TEXT_DEF"'[.scenes[]? | (scene_text)] | join("\n")' "$RESULT_FILE")
if grep -Fq "Al Bano" <<<"$NARRATION" && grep -Fq "Romina" <<<"$NARRATION"; then
    pass "testo generato cita Al Bano e Romina"
else
    fail "testo generato senza Al Bano e/o Romina"
fi

# ── 2. Entities ──────────────────────────────────────────────────────────
PERSONS=$(jq -c '[.entities.persons[]?.value] | unique' "$RESULT_FILE")
if jq -e 'index("Al Bano") != null and index("Romina Power") != null' <<<"$PERSONS" >/dev/null; then
    pass "entità PERSON: Al Bano + Romina Power"
else
    fail "entità PERSON mancanti (osservate: $PERSONS)"
fi

check_ge "entità nella timeline" '[.entity_timeline.scenes[].entities[]?] | length' 2

# ── 3. Entity images: catalog → verified → selected → materialized → bound ─
PIPELINE=$(jq -c '.overlay_audit.entity_images.pipeline // {}' "$RESULT_FILE")
for stage in retrieved verified selected materialized bound; do
    value=$(jq -r --arg stage "$stage" '.[$stage] // 0' <<<"$PIPELINE")
    if [[ "$value" =~ ^[0-9]+$ ]] && (( value >= 1 )); then
        pass "pipeline immagini.$stage: $value"
    else
        fail "pipeline immagini.$stage: atteso >= 1, osservato $value"
    fi
done

IMAGE_ASSETS=$(jq -c '[.segments[].assets.secondary_images[]?]' "$RESULT_FILE")
IMAGE_COUNT=$(jq -r 'length' <<<"$IMAGE_ASSETS")
if (( IMAGE_COUNT >= 1 )); then
    pass "asset immagine selezionati: $IMAGE_COUNT"
else
    fail "nessuna immagine in segments[].assets.secondary_images"
fi

DURABLE_COUNT=$(jq -r '
    [.[] | select(
        ((.asset_id // "") != "") and
        ((.content_sha256 // "") | test("^[a-fA-F0-9]{64}$")) and
        (((.local_path // "") != "") or ((.drive_link // "") | startswith("http")))
    )] | length
' <<<"$IMAGE_ASSETS")
if (( DURABLE_COUNT >= 1 )); then
    pass "immagini con asset_id + sha256 + locator durevole: $DURABLE_COUNT"
else
    fail "nessuna immagine con asset_id + content_sha256 + locator durevole"
fi

VERIFIED_COUNT=$(jq -r '
    [.[] | select(
        (((.verification_status // "") | ascii_downcase) == "verified") or
        (((.semantic_status // "") | ascii_downcase) == "accepted")
    )] | length
' <<<"$IMAGE_ASSETS")
if (( VERIFIED_COUNT >= 1 )); then
    pass "immagini con verdetto verificato: $VERIFIED_COUNT"
else
    fail "nessuna immagine verificata (verification_status/semantic_status)"
fi

# The renderer's prefetch resolves the provider URL only when no Drive copy
# exists, and provider images commonly answer 403 to a server-side fetch. A
# Drive copy is therefore part of the image lane's render contract, not an
# optional nicety.
DRIVE_COUNT=$(jq -r '[.[] | select((.drive_link // "") | startswith("http"))] | length' <<<"$IMAGE_ASSETS")
if (( DRIVE_COUNT >= 1 )); then
    pass "immagini pubblicate su Drive: $DRIVE_COUNT"
else
    fail "nessuna immagine con drive_link http (RenderingGen non puo prefetcharle)"
fi

# The local CAS copy must be real bytes on this host. A Drive-only answer is
# legitimate and was already covered by the durable-locator assertion above, so
# only non-empty local_path values are followed.
while IFS= read -r local_path; do
    [[ -n "$local_path" ]] || continue
    resolved="$local_path"
    [[ "$resolved" = /* ]] || resolved="$ROOT/$resolved"
    if [[ -s "$resolved" ]]; then
        pass "bytes CAS presenti: $resolved"
    else
        fail "local_path dichiarato ma non leggibile/non vuoto: $resolved"
    fi
done < <(jq -r '[.[] | .local_path? // empty] | unique[]' <<<"$IMAGE_ASSETS")

check_ge "entity_images bound" '.overlay_audit.entity_images.bound // 0' 1

# ── 4. Sealed overlay plan actually schedules an image ───────────────────
PLANNED_IMAGES=$(jq -r '
    [.overlay_plan.items[]?
     | select((.kind // "") | test("^(entity_image|image|image_chain|mixed_chain)$"))
     | select(
         (((.asset_refs // []) | length) > 0) or
         ([(.chain_segments // [])[]? | select((.asset_id // "") != "")] | length) > 0
       )] | length
' "$RESULT_FILE")
if (( PLANNED_IMAGES >= 1 )); then
    pass "overlay plan: $PLANNED_IMAGES item immagine con asset_ref"
else
    fail "overlay plan senza item immagine con asset_ref"
fi

# ── 5. Persistence ───────────────────────────────────────────────────────
check_ge "script persistito" '.script_id // 0' 1

# ── Summary ──────────────────────────────────────────────────────────────
WORDS_JSON=$(jq -c "$SCENE_TEXT_DEF"'
    [.scenes[]? | ((scene_text) | [scan("[^\\s]+")] | length)]
' "$RESULT_FILE")
WORDS_DISPLAY=$(jq -r 'join(", ")' <<<"$WORDS_JSON")
OBSERVED=$(jq -n \
    --arg run "$RUN_ID" \
    --arg job "$JOB_ID" \
    --arg status "$STATUS" \
    --argjson scenes "$SCENES" \
    --argjson words "$WORDS_JSON" \
    --argjson total_words "${TOTAL_WORDS:-0}" \
    --argjson persons "$PERSONS" \
    --argjson images "$IMAGE_COUNT" \
    --argjson durable "$DURABLE_COUNT" \
    --argjson drive "$DRIVE_COUNT" \
    --argjson pipeline "$PIPELINE" \
    --argjson planned "$PLANNED_IMAGES" \
    --argjson failures "$FAILURES" \
    '{run_id: $run, job_id: $job, status: $status, scenes: $scenes,
      words_per_scene: $words, total_words: $total_words,
      persons: $persons, image_assets: $images, durable_images: $durable,
      drive_images: $drive, pipeline: $pipeline,
      planned_image_items: $planned, failures: $failures}')
printf '%s\n' "$OBSERVED" > "$SUMMARY"

printf '\n%s%s%s\n' "$CYAN" "===== RIEPILOGO =====" "$RESET"
printf '  run            : %s\n' "$RUN_ID"
printf '  job            : %s\n' "$JOB_ID"
printf '  scene          : %s (parole: %s)\n' "$SCENES" "$WORDS_DISPLAY"
printf '  persone        : %s\n' "$PERSONS"
printf '  pipeline img   : %s\n' "$PIPELINE"
printf '  img durevoli   : %s/%s (Drive: %s)\n' "$DURABLE_COUNT" "$IMAGE_COUNT" "$DRIVE_COUNT"
printf '  overlay img    : %s\n' "$PLANNED_IMAGES"
printf '  full result    : %s\n' "$FULL"
printf '  summary        : %s\n' "$SUMMARY"

if (( FAILURES > 0 )); then
    printf '\n%sFAIL%s — %s assertion fallite\n' "$RED" "$RESET" "$FAILURES" >&2
    exit 1
fi
printf '\n%sPASS%s — tutte le assertion runtime sono passate\n' "$GREEN" "$RESET"
