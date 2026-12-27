#!/usr/bin/env bash
set -Eeuo pipefail

# Submit one JSON payload with the canonical auth/idempotency flow and wait for
# its terminal job state. Secrets are loaded by with-velox-auth and never
# printed. This is the operator path used by live certification jobs.
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
BASE_URL="${VELOX_BASE_URL:-http://127.0.0.1:8000}"
# A release tree is built from a clean commit and is not the checkout that
# submits the job: requiring identical revisions would refuse every operational
# run. The flag skips only the revision comparison; /ready and the disk gate
# still apply, so a stale or dirty server cannot masquerade as deployable.
ALLOW_SERVER_REVISION="${VELOX_ALLOW_SERVER_REVISION:-0}"
ACK_PREVIOUS_FAILURE=""
ACK_PREVIOUS_FAILURE_SET=0
ACK_PROJECT_SUCCESS=""
ACK_PROJECT_SUCCESS_SET=0
if (( $# > 0 )); then
  filtered_args=()
  args=("$@")
  for (( i=0; i<${#args[@]}; i++ )); do
    arg="${args[$i]}"
    case "$arg" in
      --allow-server-revision|--allow-commit-drift) ALLOW_SERVER_REVISION=1 ;;
      --await-delivery) VELOX_AWAIT_DELIVERY=1 ;;
      --no-await-delivery) VELOX_AWAIT_DELIVERY=0 ;;
      --ack-previous-failure)
        (( i+1 < ${#args[@]} )) || { echo "--ack-previous-failure richiede un motivo" >&2; exit 2; }
        i=$((i+1))
        ACK_PREVIOUS_FAILURE="${args[$i]}"
        ACK_PREVIOUS_FAILURE_SET=1
        ;;
      --ack-previous-failure=*) ACK_PREVIOUS_FAILURE="${arg#*=}"; ACK_PREVIOUS_FAILURE_SET=1 ;;
      --ack-project-success)
        (( i+1 < ${#args[@]} )) || { echo "--ack-project-success richiede un motivo" >&2; exit 2; }
        i=$((i+1))
        ACK_PROJECT_SUCCESS="${args[$i]}"
        ACK_PROJECT_SUCCESS_SET=1
        ;;
      --ack-project-success=*) ACK_PROJECT_SUCCESS="${arg#*=}"; ACK_PROJECT_SUCCESS_SET=1 ;;
      *) filtered_args+=("$arg") ;;
    esac
  done
  set -- ${filtered_args[@]+"${filtered_args[@]}"}
fi
if (( ACK_PREVIOUS_FAILURE_SET )) && [[ -z "${ACK_PREVIOUS_FAILURE//[[:space:]]/}" ]]; then
  echo "--ack-previous-failure richiede un motivo non vuoto" >&2; exit 2
fi
if (( ACK_PROJECT_SUCCESS_SET )) && [[ -z "${ACK_PROJECT_SUCCESS//[[:space:]]/}" ]]; then
  echo "--ack-project-success richiede un motivo non vuoto" >&2; exit 2
fi
GUARD_STATE_FILE="${VELOX_GUARD_STATE_FILE:-${XDG_STATE_HOME:-${HOME:-/tmp}/.local/state}/pipelinegen/submit-circuit-breaker.json}"
[[ "$ALLOW_SERVER_REVISION" == "0" || "$ALLOW_SERVER_REVISION" == "1" ]] || {
  echo "VELOX_ALLOW_SERVER_REVISION deve essere 0 o 1" >&2; exit 2
}
PAYLOAD="${1:?usage: submit-and-poll.sh PAYLOAD.json PROJECT [IDEMPOTENCY_KEY] [TIMEOUT_SECONDS] [--allow-server-revision|--ack-previous-failure \"<motivo-fix>\"|--ack-project-success \"<motivo-rerun>\"]}"
PROJECT="${2:?usage: submit-and-poll.sh PAYLOAD.json PROJECT [IDEMPOTENCY_KEY] [TIMEOUT_SECONDS]}"
IDEMPOTENCY_KEY="${3:-$(basename "$PAYLOAD" .json)-$(date -u +%Y%m%dT%H%M%SZ)}"
TIMEOUT_SECONDS="${4:-3600}"
# Optional local manifest (ticket 14): one JSON row per episode with project,
# payload digest, idempotency key and the job id the server accepted. A retry
# with the same key and payload resumes that job instead of submitting a second
# one, and the operator keeps an auditable record of what was sent.
MANIFEST="${VELOX_MANIFEST:-}"
INTERVAL_SECONDS="${VELOX_POLL_INTERVAL_SECONDS:-3}"
WAIT_DRIVE_PUBLISHED="${VELOX_WAIT_DRIVE_PUBLISHED:-0}"
# Extraction jobs expose result.delivery (ticket 21). When present, a
# SUCCEEDED status is not the terminal boundary until terminal=true. Script
# jobs have no delivery block, so the default is inert for them.
AWAIT_DELIVERY="${VELOX_AWAIT_DELIVERY:-1}"
# The same floor the artifact staging layer enforces (2 GiB): submitting a run
# that cannot stage its own output only burns a worker and ends in
# `ErrDiskSpaceLow` after the render. Keep the two numbers aligned.
MIN_FREE_BYTES="${VELOX_MIN_FREE_BYTES:-2147483648}"
# The fixed floor is only one of three conditions. A percentage of the actual
# filesystem protects large volumes where 2 GiB is noise, and an explicit
# staging estimate protects a retry that must hold input + output + cache at
# once. The required amount is the maximum of the three.
# The floor (2 GiB) and the explicit staging need are the real requirements;
# a flat 5% on a 319 GB volume demanded ~17 GB even for a 0.5 GB job and made
# every command pass an override. 2% stays as a large-volume guard only.
MIN_FREE_PERCENT="${VELOX_MIN_FREE_PERCENT:-2}"
REQUIRED_STAGING_BYTES="${VELOX_REQUIRED_STAGING_BYTES:-0}"
# Probe the filesystem the worker will write to, not necessarily the checkout
# that submits the request.
WORKER_ROOT="${VELOX_WORKER_ROOT:-$ROOT}"
DF_BIN="${VELOX_DF_BIN:-df}"
CURL_BIN="${VELOX_CURL_BIN:-curl}"
# The polling loop runs inside the auth wrapper's child shell; export the
# resolved binary so the override (and the test harness) survives that seam.
export CURL_BIN
AUTH_BIN="${VELOX_AUTH_BIN:-$ROOT/scripts/with-velox-auth}"

[[ -r "$PAYLOAD" ]] || { echo "payload non leggibile: $PAYLOAD" >&2; exit 2; }
if [[ -n "$MANIFEST" ]]; then
  manifest_dir="$(dirname "$MANIFEST")"
  if ! mkdir -p "$manifest_dir"; then
    echo "manifest: impossibile creare la cartella $manifest_dir" >&2
    exit 2
  fi
fi
[[ "$TIMEOUT_SECONDS" =~ ^[0-9]+$ ]] || { echo "timeout non valido: $TIMEOUT_SECONDS" >&2; exit 2; }
[[ "$MIN_FREE_BYTES" =~ ^[0-9]+$ ]] || { echo "VELOX_MIN_FREE_BYTES non valido: $MIN_FREE_BYTES" >&2; exit 2; }
[[ "$MIN_FREE_PERCENT" =~ ^[0-9]+$ ]] && (( MIN_FREE_PERCENT <= 100 )) || { echo "VELOX_MIN_FREE_PERCENT non valido: $MIN_FREE_PERCENT" >&2; exit 2; }
[[ "$REQUIRED_STAGING_BYTES" =~ ^[0-9]+$ ]] || { echo "VELOX_REQUIRED_STAGING_BYTES non valido: $REQUIRED_STAGING_BYTES" >&2; exit 2; }
[[ "$WAIT_DRIVE_PUBLISHED" == "0" || "$WAIT_DRIVE_PUBLISHED" == "1" ]] || { echo "VELOX_WAIT_DRIVE_PUBLISHED deve essere 0 o 1" >&2; exit 2; }
[[ "$AWAIT_DELIVERY" == "0" || "$AWAIT_DELIVERY" == "1" ]] || {
  echo "VELOX_AWAIT_DELIVERY deve essere 0 o 1" >&2; exit 2;
}
# The polling loop runs inside the auth wrapper's child shell; without the
# export the success branch referenced an unset variable under `set -u` and
# killed the summary after a job that had already delivered (r9b/r10).
export AWAIT_DELIVERY

# drift_is_documentation_only reports whether the running revision is an
# ancestor of the checkout and the only paths between the two are docs, job
# payloads, or Go test files. Paths are matched against the tree, so a rename
# from `docs/x.md` to `internal/x.go` is still code and still fails closed.
drift_is_documentation_only() {
  local server_commit="$1" local_commit="$2" path
  [[ -n "$server_commit" ]] || return 1
  git -C "$ROOT" rev-parse --verify --quiet "${server_commit}^{commit}" >/dev/null 2>&1 || return 1
  git -C "$ROOT" merge-base --is-ancestor "$server_commit" "$local_commit" 2>/dev/null || return 1
  while IFS= read -r path; do
    [[ -n "$path" ]] || continue
    case "$path" in
      docs/*|ops/jobs/*|*.md|*_test.go) continue ;;
      *) return 1 ;;
    esac
  done < <(git -C "$ROOT" diff --name-only "$server_commit..$local_commit")
  return 0
}

# ready_is_green is the release-tree contract: a server whose checkout is not
# the submitting HEAD must still answer /ready, which means a clean build and a
# wired final-job handoff. It never replaces the disk or payload gates.
ready_is_green() {
  # The probe itself can take 3-4 s when the 60 s ready cache is cold (all
  # ~17 probes run once). A 3 s client timeout failed the revision-drift gate
  # even when /ready answered 200 right after (ticket 03, 2026-12-16).
  "$CURL_BIN" -fsS --max-time 20 "$BASE_URL/ready" >/dev/null 2>&1
}

# Fail before the Master creates an attempt, not after the render. Both checks
# are the failures that actually blocked the 2026-11-03 runs: a full disk
# (`free disk space below minimum`) and a service that was not answering.
preflight() {
  local total_kb free_kb total_bytes free_bytes required_bytes percent_bytes health_json server_commit local_commit server_temp
  if ! health_json=$("$CURL_BIN" -fsS --max-time 3 "$BASE_URL/health"); then
    printf 'preflight: %s/health non risponde; avvia il servizio prima del submit\n' "$BASE_URL" >&2
    return 3
  fi
  server_commit=$(printf '%s' "$health_json" | jq -r '.build.git_commit // empty')
  local_commit=$(git -C "$ROOT" rev-parse --short=12 HEAD)
  # Ticket 13: a dirty build is never attributable to a release SHA. Fail before
  # creating an attempt; --allow-server-revision cannot bypass this.
  local server_dirty
  server_dirty=$(printf '%s' "$health_json" | jq -r '(.git_dirty // .build.git_dirty // false) | tostring')
  if [[ "$server_dirty" == "true" ]]; then
    printf 'preflight: il server gira con git_dirty=true (revisione %s non attribuibile); esegui scripts/deploy/deploy-release.sh <sha> --drain prima del submit\n' "${server_commit:-missing}" >&2
    return 3
  fi
  # A required fix is a hard, non-bypassable gate: --allow-server-revision can
  # accept a release tree, but it must not accept a binary that predates a
  # commit the payload depends on (ticket belen-stefano-postmortem/10).
  local required_fix="${VELOX_REQUIRED_FIX:-}"
  if [[ -n "$required_fix" ]]; then
    local server_full
    if ! server_full=$(git -C "$ROOT" rev-parse --verify --quiet "${server_commit}^{commit}"); then
      printf 'preflight: required_fix=%s ma il commit del server (%s) non è nel checkout locale; impossibile provare il fix\n' "$required_fix" "${server_commit:-missing}" >&2
      return 3
    fi
    if ! git -C "$ROOT" rev-parse --verify --quiet "${required_fix}^{commit}" >/dev/null 2>&1; then
      printf 'preflight: VELOX_REQUIRED_FIX=%s non è un commit del checkout\n' "$required_fix" >&2
      return 3
    fi
    if ! git -C "$ROOT" merge-base --is-ancestor "$required_fix" "$server_full" 2>/dev/null; then
      printf 'preflight: il server %s non contiene il fix richiesto %s; esegui il deploy di una revisione che lo includa (bypass non disponibile)\n' "$server_full" "$required_fix" >&2
      return 3
    fi
    printf 'preflight: required_fix=%s presente nel server=%s\n' "$required_fix" "$server_full" >&2
  fi
  if [[ -z "$server_commit" || "$local_commit" != "$server_commit"* ]]; then
    # A commit is not the same thing as a code identity: `docs/`, `ops/jobs/`
    # payloads and any `*.md` never reach the binary, so a documentation-only
    # commit must not force a redeploy before every live run. Accept the drift
    # only when the running revision is an ancestor of HEAD AND every path
    # between them is documentation or a job payload. Anything else (code,
    # config, migrations, unknown history) stays a hard failure — unless the
    # operator declares a release tree: then /ready is the authority.
    if [[ "$ALLOW_SERVER_REVISION" == "1" ]]; then
      if ! ready_is_green; then
        printf 'preflight: revision drift server=%s checkout=%s accettato solo con /ready 200; il server non è pronto (dirty build o handoff final job assente)\n' "${server_commit:-missing}" "$local_commit" >&2
        return 3
      fi
      printf 'preflight: revisione del release tree accettata server=%s checkout=%s (/ready=200, /ready è l autorità)\n' "${server_commit:-missing}" "$local_commit" >&2
    elif ! drift_is_documentation_only "$server_commit" "$local_commit"; then
      printf 'preflight: drift commit server=%s checkout=%s; verifica con `make deploy-status`, poi esegui `scripts/deploy/pipelinegen_deploy.sh` prima del submit\n' "${server_commit:-missing}" "$local_commit" >&2
      return 3
    fi
    printf 'preflight: drift documentale accettato server=%s checkout=%s; nessun path di codice fra le due revisioni\n' "$server_commit" "$local_commit" >&2
  fi
  server_temp=$(printf '%s' "$health_json" | jq -r '.temp_dir // empty')
  if [[ -n "$server_temp" ]]; then
    WORKER_ROOT="$server_temp"
  fi
  read -r total_kb free_kb < <("$DF_BIN" -Pk "$WORKER_ROOT" | awk 'NR==2 {print $2, $4}')
  if [[ ! "$total_kb" =~ ^[0-9]+$ || ! "$free_kb" =~ ^[0-9]+$ ]]; then
    echo "preflight: impossibile leggere lo spazio libero di $WORKER_ROOT" >&2
    return 2
  fi
  total_bytes=$(( total_kb * 1024 ))
  free_bytes=$(( free_kb * 1024 ))
  required_bytes=$MIN_FREE_BYTES
  if (( MIN_FREE_PERCENT > 0 )); then
    percent_bytes=$(( total_bytes * MIN_FREE_PERCENT / 100 ))
    if (( percent_bytes > required_bytes )); then required_bytes=$percent_bytes; fi
  fi
  if (( REQUIRED_STAGING_BYTES > required_bytes )); then required_bytes=$REQUIRED_STAGING_BYTES; fi
  if (( free_bytes < required_bytes )); then
    printf 'preflight: solo %s byte liberi su %s (richiesti %s = max(floor=%s, percent=%s%%, staging=%s)); libera spazio prima del submit\n' \
      "$free_bytes" "$WORKER_ROOT" "$required_bytes" "$MIN_FREE_BYTES" "$MIN_FREE_PERCENT" "$REQUIRED_STAGING_BYTES" >&2
    return 3
  fi
  printf 'preflight: free=%s total=%s required=%s root=%s commit=%s health=OK payload=%s\n' \
    "$free_bytes" "$total_bytes" "$required_bytes" "$WORKER_ROOT" "$server_commit" "$PAYLOAD" >&2
}

# VELOX_SKIP_LOCAL_PREFLIGHT skips ONLY health/disk/revision. The API payload
# gate in run_submit_or_preflight below is never optional. VELOX_SKIP_PREFLIGHT
# is the deprecated spelling: it maps here with a warning so a script written
# before the split cannot silently keep its old reach.
if [[ "${VELOX_SKIP_PREFLIGHT:-0}" == "1" && "${VELOX_SKIP_LOCAL_PREFLIGHT:-0}" != "1" ]]; then
  echo "preflight: VELOX_SKIP_PREFLIGHT è deprecato; usare VELOX_SKIP_LOCAL_PREFLIGHT=1 (salta solo health/disco/revisione, MAI /api/script/preflight)" >&2
  VELOX_SKIP_LOCAL_PREFLIGHT=1
fi
if [[ "${VELOX_SKIP_LOCAL_PREFLIGHT:-0}" != "1" ]]; then
  preflight || exit $?
else
  echo "preflight locale saltato (VELOX_SKIP_LOCAL_PREFLIGHT=1): /api/script/preflight resta obbligatorio" >&2
fi

# run_submit_or_preflight owns the authenticated half of the flow. The first
# argument selects the terminal boundary: 1 stops after /api/script/preflight
# (the operator's VELOX_PREFLIGHT_ONLY), 0 also submits and polls. Both modes
# run the SAME payload gate: a "preflight only" that skipped the API gate was
# a false green that cost a submitted job (2026-12-06, ticket 04).
# Certified terminal metrics (ticket 13): prefer the DeliveryManifest carried
# by the job result/artifact metadata, with a conservative read-only fallback
# for legacy jobs that predate the manifest fields. Defined in the parent and
# exported so the inner auth-wrapped shell can call it.
print_delivery_summary() {
  local body="$1"
  printf '%s' "$body" | jq -r --arg job_id "$job_id" '
    def n($v): if ($v | type) == "number" then $v else null end;
    (.result.result // .result // {}) as $r |
    (first(
      ($r.delivery_manifest | select(type == "object")),
      (($r.delivery // {}).delivery_manifest | select(type == "object")),
      ([$r.artifacts[]? | (((.artifact_metadata // {}).delivery_manifest // (.metadata // {}).delivery_manifest // empty))] | first | select(. != null)),
      ([.. | objects | select((((.artifact_metadata? // {}).delivery_manifest? // null)) != null) | .artifact_metadata.delivery_manifest] | first | select(. != null))
    ) // {}) as $m |
    (n($m.duration_audio_s) // (if ((n($r.final_audio.duration_us) // 0) > 0) then $r.final_audio.duration_us / 1000000 elif ((n($r.final_audio.duration_ms) // 0) > 0) then $r.final_audio.duration_ms / 1000 else 0 end)) as $audio_s |
    (n($m.duration_video_s) // (if ((n($r.local_final_video.duration_us) // 0) > 0) then $r.local_final_video.duration_us / 1000000 elif ((n($r.canonical_timeline.duration_us) // 0) > 0) then $r.canonical_timeline.duration_us / 1000000 else $audio_s end)) as $video_s |
    (n($r.local_final_video.fps) // 24) as $fps |
    (n($m.av_delta_frames) // ((($video_s - $audio_s) * $fps) | round)) as $delta |
    (n($m.original_clips_s) // (([($m.render_placements[]? | (((n(.source_out_us) // 0) - (n(.source_in_us) // 0)) / 1000000))] | add) // 0)) as $orig_s |
    (n($m.epilogue_tts_s) // (([($m.narrated_placements[]? | select((((.segment_id // "") + " " + (.scene_id // "")) | ascii_downcase | test("epilog|outro"))) | ((n(.duration_ms) // 0) / 1000))] | add) // 0)) as $epi_s |
    (if (($m.unique_voice_profiles // null) | type) == "array" then $m.unique_voice_profiles
     elif (($m.unique_voice_profiles // null) | type) == "number" then []
     else ([($m.narrated_placements[]? | ([.provider, .voice, .pitch, .rate] | map((. // "") | tostring) | join("|")) | select((gsub("\\|"; "")) | length > 0))] | unique)
     end) as $profiles |
    ($m.manifest_sha256 // "") as $manifest_sha |
    ($m.final_mp4_sha256 // $m.final_video_sha256 // ($r.final_video.sha256 // "") // "") as $mp4_sha |
    "CERTIFIED_SUMMARY job_id=\($job_id) duration_video_s=\($video_s) duration_audio_s=\($audio_s) av_delta_frames=\($delta) original_clips_s=\($orig_s) epilogue_tts_s=\($epi_s) unique_voice_profiles=\($profiles | length) \($profiles | tojson) manifest_sha256=\($manifest_sha) final_mp4_sha256=\($mp4_sha)"
  ' 2>/dev/null || true
}
payload_episode_id() {
  local payload="$1" project="$2" episode
  episode=$(jq -r '(.episode_id // .episodeId // .items[0].episode_id // .items[0].episodeId // "") | tostring' "$payload" 2>/dev/null || true)
  [[ -n "$episode" ]] || episode="$project"
  printf '%s' "$episode"
}

# Ticket 13 local circuit breaker: one ledger row per project+episode. A
# deterministic failure blocks the next submit until the operator acknowledges
# it with a reason; a successful terminal job clears the row.
record_guard_failure() {
  local guard_file="$1" guard_key="$2" project="$3" episode_id="$4" job_id="$5" payload_sha="$6" ack_previous="$7" failure_body="$8"
  [[ -n "$guard_file" ]] || return 0
  local err_code err_class det at tmp
  err_code=$(printf '%s' "$failure_body" | jq -r '(.error.code // .result.error.code // .error_code // .result.result.error_code // .failure_class // .error // "FAILED") | if type == "object" then (.code // .message // "FAILED") else tostring end | gsub("[\\r\\n]"; " ") | .[0:200]' 2>/dev/null || echo "FAILED")
  [[ -n "$err_code" ]] || err_code="FAILED"
  err_class=$(printf '%s' "$failure_body" | jq -r '(.error.class // .result.error.class // .failure_class // .result.failure_class // .error_class // "") | tostring' 2>/dev/null || true)
  det=false
  case "$err_class" in deterministic*|contract*) det=true ;; esac
  case "$err_code" in
    DURATION_SHORTFALL_AT_RUNTIME|COMPILING_AUDIO_FAILED|SOURCE_WINDOW_BEYOND_ASSET|SCENE_TTS_EXCEEDS_VISUAL_SOURCE|TTS_DURATION_EXCEEDS_CLIP_SOURCE|STOCK_VALIDATION_FAILED|LOCALIZED_RENDER_WINDOW_EXCEEDS_CLIP|VOICE_PROFILE_DRIFT_DETECTED|FINAL_JOB_*) det=true ;;
  esac
  if [[ "$det" != "true" && "$failure_body" == *deterministic_contract* ]]; then det=true; fi
  mkdir -p "$(dirname "$guard_file")" 2>/dev/null || true
  tmp="$guard_file.tmp.$$"
  if [[ -s "$guard_file" ]]; then cp "$guard_file" "$tmp" 2>/dev/null || printf '{}' > "$tmp"; else printf '{}' > "$tmp"; fi
  at=$(date -u +%Y-%m-%dT%H:%M:%SZ)
  if jq --arg key "$guard_key" --arg project "$project" --arg episode "$episode_id" --arg job "$job_id" --arg code "$err_code" --arg class "$err_class" --arg sha "$payload_sha" --arg at "$at" --arg ack "$ack_previous" --argjson det "$([[ "$det" == "true" ]] && echo true || echo false)" '
    .[$key] = {
      project: $project, episode_id: $episode,
      job_id: $job, error_code: $code, error_class: $class,
      payload_sha256: $sha, deterministic: $det,
      acknowledged: (($ack | length) > 0), ack_reason: $ack, failed_at: $at,
      consecutive: (((.[$key].consecutive // 0) + 1))
    }' "$tmp" > "${tmp}.out" 2>/dev/null; then
    mv -f "${tmp}.out" "$tmp" 2>/dev/null && mv -f "$tmp" "$guard_file" 2>/dev/null || true
  else
    rm -f "$tmp" "${tmp}.out" 2>/dev/null || true
  fi
}

clear_guard_failure() {
  local guard_file="$1" guard_key="$2" tmp
  [[ -n "$guard_file" && -s "$guard_file" ]] || return 0
  tmp="$guard_file.tmp.$$"
  if jq --arg key "$guard_key" 'del(.[$key])' "$guard_file" > "$tmp" 2>/dev/null; then
    mv -f "$tmp" "$guard_file" 2>/dev/null || rm -f "$tmp"
  else
    rm -f "$tmp"
  fi
}

check_guard() {
  local guard_file="$1" guard_key="$2" project="$3" episode_id="$4" payload_sha="$5" ack_previous="$6" prev_guard prev_det prev_job prev_code prev_class prev_sha prev_at changed
  [[ -n "$guard_file" && -s "$guard_file" ]] || return 0
  prev_guard=$(jq -c --arg key "$guard_key" '.[$key] // empty' "$guard_file" 2>/dev/null || true)
  [[ -n "$prev_guard" && "$prev_guard" != "null" ]] || return 0
  prev_det=$(printf '%s' "$prev_guard" | jq -r '.deterministic // false')
  [[ "$prev_det" == "true" ]] || return 0
  prev_job=$(printf '%s' "$prev_guard" | jq -r '.job_id // "unknown"')
  prev_code=$(printf '%s' "$prev_guard" | jq -r '.error_code // "unknown"')
  prev_class=$(printf '%s' "$prev_guard" | jq -r '.error_class // ""')
  prev_sha=$(printf '%s' "$prev_guard" | jq -r '.payload_sha256 // ""')
  prev_at=$(printf '%s' "$prev_guard" | jq -r '.failed_at // ""')
  if [[ -z "$ack_previous" ]]; then
    changed=false
    if [[ -n "$payload_sha" && "$payload_sha" != "$prev_sha" ]]; then changed=true; fi
    printf 'CIRCUIT_BREAKER: ultimo job %s per project=%s episode=%s fallito in modo deterministico (code=%s class=%s payload_changed=%s failed_at=%s); correggi il payload e risottometti con --ack-previous-failure "<motivo-fix>"\n' "$prev_job" "$project" "$episode_id" "$prev_code" "$prev_class" "$changed" "$prev_at" >&2
    exit 1
  fi
  printf 'CIRCUIT_BREAKER: failure precedente job=%s code=%s acknowledged: %s\n' "$prev_job" "$prev_code" "$ack_previous" >&2
}

# Ticket 08 (risoluzione-20261216): refuse to recompute an episode that
# already has a SUCCEEDED script.generate job. On 2026-12-16 four Garlasco
# episodes were rendered again after a successful v1 (about 2.9 h of wasted
# GPU time); the deterministic-failure circuit breaker did not cover this case.
# Override with --ack-project-success "<motivo>" or VELOX_ALLOW_PROJECT_RERUN=1.
check_existing_success() {
  local project="$1" ack="$2" db="${VELOX_JOBS_DB:-$ROOT/data/jobs/jobs.db.sqlite}" rows
  if [[ "${VELOX_ALLOW_PROJECT_RERUN:-0}" == "1" ]]; then
    printf 'PROJECT_ALREADY_SUCCEEDED: controllo saltato (VELOX_ALLOW_PROJECT_RERUN=1) project=%s\n' "$project" >&2
    return 0
  fi
  [[ -r "$db" ]] || return 0
  command -v sqlite3 >/dev/null 2>&1 || return 0
  if [[ ! "$project" =~ ^[A-Za-z0-9_.-]+$ ]]; then
    printf 'guard: project non valido per il controllo SUCCEEDED: %s\n' "$project" >&2
    return 0
  fi
  rows=$(sqlite3 -readonly "$db" \
    "select id||' status='||status||' completed='||coalesce(substr(completed_at,1,16),'-')||' key='||idempotency_key from jobs where type='script.generate' and project='$project' and status='SUCCEEDED' order by completed_at desc limit 3;" 2>/dev/null) || return 0
  [[ -n "$rows" ]] || return 0
  if [[ -z "$ack" ]]; then
    printf 'PROJECT_ALREADY_SUCCEEDED: project=%s ha gia un job SUCCEEDED:\n%s\n' "$project" "$rows" >&2
    printf 'PROJECT_ALREADY_SUCCEEDED: per ri-eseguire serve --ack-project-success "<motivo>"\n' >&2
    exit 1
  fi
  printf 'PROJECT_ALREADY_SUCCEEDED: ri-esecuzione autorizzata project=%s motivo=%s\n%s\n' "$project" "$ack" "$rows" >&2
}

export -f print_delivery_summary payload_episode_id record_guard_failure clear_guard_failure check_guard

run_submit_or_preflight() {
  local api_only="$1"
  shift
  "$AUTH_BIN" bash -c '
  set -Eeuo pipefail
  payload="$1"
  project="$2"
  idem="$3"
  base="$4"
  manifest="$9"
  ack_previous="${10:-}"
  guard_file="${11:-}"
  request_json() {
    local allow_http_error="$1" url="$2" response status body rc
    shift 2
    if response=$(printf "%s\n" "header = \"X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN\"" "header = \"Content-Type: application/json\"" |
      "$CURL_BIN" --config - -sS --retry 3 --retry-delay 2 --max-time 30 \
      -w "%{http_code}" -X POST "$url" "$@"); then
      rc=0
    else
      rc=$?
    fi
    status="${response: -3}"
    body="$response"
    if [[ "$status" =~ ^[0-9][0-9][0-9]$ ]]; then
      body="${response:0:${#response}-3}"
    else
      status=""
    fi
    if (( rc != 0 )) || { (( allow_http_error == 0 )) && [[ ! "$status" =~ ^2[0-9][0-9]$ ]]; }; then
      printf "HTTP request failed (status=%s, curl=%s): %s\\n" "$status" "$rc" "$url" >&2
      [[ -z "$body" ]] || printf "%s\\n" "$body" >&2
      return 1
    fi
    printf "%s" "$body"
  }
  # print_timing renders the canonical /full timing projection at the terminal
  # boundary. Before this, answering "how long did the video take?" required
  # grepping a transcript and produced a fabricated multi-hour estimate while
  # the real runs were 4m00s-4m25s (2026-12-09).
  print_timing() {
    local body="$1"
    printf "%s" "$body" | jq -r "
      if (.timing == null or .timing.wall_ms == null) then
        \"TIMING unavailable: no persisted run report for this job\"
      else
        \"TIMING wall=\((.timing.wall_ms // 0) / 1000)s queue=\((.timing.queue_wait_ms // 0) / 1000)s bottleneck=\(.timing.bottleneck_stage // \"unattributed\") (\(.timing.bottleneck_percent // 0)%) phases=\(((.timing.stages // []) | length))\",
        ((.timing.critical_path // [])[] | \"  \(.name): \((.duration_ms // 0) / 1000)s (\(.percent // 0)%)\")
      end"
  }
  # A 422 is a payload verdict, not a transport failure: keep the body so the
  # operator sees the gate errors instead of a bare HTTP status.
  preflight=$(request_json 1 "$base/api/script/preflight" --data-binary "@$payload")
  if ! printf "%s" "$preflight" | jq -e ".ok == true" >/dev/null; then
    printf "preflight non ammesso; non invio il job:\\n%s\\n" "$preflight" >&2
    exit 1
  fi
  printf "%s\\n" "$preflight" | jq -c "{ok, items, clips, final_job: (.delivery_mode == \"final_video\"), delivery_mode, warnings, unverified, errors}"
  # The stock line makes a degraded visual source visible BEFORE the submit:
  # a 30-minute video built from two fixed clips is not a detail (ticket 12).
  printf "%s\\n" "$preflight" | jq -r "
    if .stock_summary == null then empty else
      \"stock: pool=\(if (.stock_summary.source == \"pool\" or .stock_summary.source == \"mixed\") then \"yes\" else \"no\" end)\" +
      \" distinct=\(.stock_summary.distinct_assets)\" +
      \" intro=\(.stock_summary.intro_clips)\" +
      \" (soglia: \(.stock_summary.threshold_assets) / pool)\"
    end"
  if [[ "$8" == "1" ]]; then
    exit 0
  fi
  payload_sha=""
  if command -v sha256sum >/dev/null 2>&1; then
    payload_sha=$(sha256sum "$payload" | cut -d" " -f1)
  elif command -v shasum >/dev/null 2>&1; then
    payload_sha=$(shasum -a 256 "$payload" | cut -d" " -f1)
  fi
  episode_id=$(payload_episode_id "$payload" "$project")
  guard_key="$project:$episode_id"
  check_guard "$guard_file" "$guard_key" "$project" "$episode_id" "$payload_sha" "$ack_previous"
  job_id=""
  if [[ -n "$manifest" && -s "$manifest" ]]; then
    saved_key=$(jq -r ".idempotency_key // empty" "$manifest")
    saved_sha=$(jq -r ".payload_sha256 // empty" "$manifest")
    saved_job=$(jq -r ".job_id // empty" "$manifest")
    if [[ -n "$saved_job" && "$saved_key" == "$idem" && -n "$payload_sha" && "$saved_sha" == "$payload_sha" ]]; then
      printf "manifest: resume job_id=%s key=%s payload_sha256=%s (same payload, no resubmit)\n" "$saved_job" "$idem" "$payload_sha" >&2
      job_id="$saved_job"
    elif [[ -n "$saved_key" && "$saved_key" == "$idem" ]]; then
      printf "manifest: key %s is already bound to a different payload (sha %s != %s); use a new idempotency key\n" "$idem" "$saved_sha" "$payload_sha" >&2
      exit 1
    fi
  fi
  if [[ -z "$job_id" ]]; then
    response=$(request_json 0 "$base/api/script/generate" \
      -H "Idempotency-Key: $idem" --data-binary "@$payload")
    job_id=$(printf "%s" "$response" | jq -r ".job_id // empty")
    [[ -n "$job_id" ]] || { printf "%s\n" "$response"; exit 1; }
    printf "%s\n" "$response" | jq --arg project "$project" --arg key "$idem" \
      ". + {project: \$project, idempotency_key: \$key}"
    if [[ -n "$manifest" ]]; then
      tmp="$manifest.tmp.$$"
      if jq -n --arg project "$project" --arg key "$idem" --arg job "$job_id" \
          --arg payload "$payload" --arg sha "$payload_sha" --arg at "$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
          "{project: \$project, idempotency_key: \$key, job_id: \$job, payload: \$payload, payload_sha256: \$sha, created_at: \$at}" > "$tmp" \
          && mv -f "$tmp" "$manifest"; then
        :
      else
        rm -f "$tmp"
        echo "manifest: scrittura fallita per $manifest (job_id=$job_id; il polling continua)" >&2
      fi
    fi
  fi
  deadline=$(( $(date +%s) + $5 ))
  misses=0
  polling_unavailable=0
  waiting_for_children_reported=0
  waiting_for_drive_reported=0
  waiting_for_delivery_reported=0
  queue_wait_started=$(date +%s)
  queue_warn_seconds="${VELOX_QUEUE_WAIT_WARN_SECONDS:-2700}"
  queue_wait_warned=0
  # ticket 05 (2026-12-16): wait on the lightweight /status long-poll while the
  # job is non-terminal, then fetch /full ONCE when it reaches a terminal state
  # (and keep /full for the post-terminal children/delivery tail).
  status_revision=0
  full_polling=0
  while (( $(date +%s) < deadline )); do
    if (( full_polling == 0 )); then
      if ! status_body=$(printf "%s\n" "header = \"X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN\"" |
        "$CURL_BIN" --config - -fsS --max-time 35 \
        "$base/api/jobs/$job_id/status?wait=25s&since_revision=$status_revision"); then
        misses=$((misses + 1))
        if (( misses >= 5 && polling_unavailable == 0 )); then
          echo "POLLING_UNAVAILABLE job_id=$job_id consecutive_misses=$misses (JOB_FAILED not inferred; still polling)" >&2
          polling_unavailable=1
        fi
        sleep "$6"
        continue
      fi
      if (( polling_unavailable == 1 )); then
        echo "POLLING_RECOVERED job_id=$job_id" >&2
        polling_unavailable=0
      fi
      misses=0
      new_revision=$(printf "%s" "$status_body" | jq -r ".revision // empty" 2>/dev/null || true)
      if [[ "$new_revision" =~ ^[0-9]+$ ]]; then status_revision=$new_revision; fi
      fast_status=$(printf "%s" "$status_body" | jq -r ".status // \"UNKNOWN\"" 2>/dev/null || echo UNKNOWN)
      if [[ "$fast_status" == "QUEUED" || "$fast_status" == "PENDING" ]]; then
        queue_wait_secs=$(( $(date +%s) - queue_wait_started ))
        if (( queue_wait_secs >= queue_warn_seconds && queue_wait_warned == 0 )); then
          echo "QUEUE_WAIT_BUDGET_EXCEEDED job_id=$job_id waited=${queue_wait_secs}s threshold=${queue_warn_seconds}s (TP-12: waiting in queue; no job was cancelled)" >&2
          queue_wait_warned=1
        fi
      fi
      case "$fast_status" in
        SUCCEEDED|COMPLETED|SUCCESS|DONE|FAILED|ERROR|CANCELLED|REJECTED|DEAD_LETTER)
          full_polling=1
          ;;
        *)
          continue
          ;;
      esac
    fi
    # POLLING_UNAVAILABLE is an observation of the transport, not a verdict on
    # the remote job. A long render can outlive a transient master/network
    # outage, so after five consecutive misses the loop reports the distinct
    # observation and keeps watching the SAME job id. It never resubmits.
    if ! body=$(printf "%s\n" "header = \"X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN\"" |
      "$CURL_BIN" --config - -fsS --max-time 30 \
      "$base/api/jobs/$job_id/full"); then
      misses=$((misses + 1))
      if (( misses >= 5 && polling_unavailable == 0 )); then
        echo "POLLING_UNAVAILABLE job_id=$job_id consecutive_misses=$misses (JOB_FAILED not inferred; still polling)" >&2
        polling_unavailable=1
      fi
      sleep "$6"
      continue
    fi
    if (( polling_unavailable == 1 )); then
      echo "POLLING_RECOVERED job_id=$job_id" >&2
      polling_unavailable=0
    fi
    misses=0
    status=$(printf "%s" "$body" | jq -r ".status // .job.status // \"UNKNOWN\"")
    parent_state=$(printf "%s" "$body" | jq -r ".result.parent_state // .result.result.parent_state // \"\"")
    case "$status" in
      SUCCEEDED|COMPLETED|SUCCESS|DONE)
        child_count=$(printf "%s" "$body" | jq -r "(.result.child_job_ids // .result.result.child_job_ids // []) | length")
        if [[ "$parent_state" == "waiting_children" || ( "$child_count" -gt 0 && -z "$parent_state" ) ]]; then
          if (( waiting_for_children_reported == 0 )); then
            printf "parent job %s accepted its envelope; waiting for %s child jobs to reach terminal status\n" "$job_id" "$child_count" >&2
            waiting_for_children_reported=1
          fi
          sleep "$6"
          continue
        fi
        if [[ "$parent_state" == "partial_success" || "$parent_state" == "failed_terminal" ]]; then
          printf "%s\n" "$body" | jq --arg job_id "$job_id" \
            "{job_id: \$job_id, status, parent_state: .result.parent_state, total_items: .result.total_items, succeeded_count: .result.succeeded_count, failed_count: .result.failed_count, child_job_ids: .result.child_job_ids, stage_progress: .result.stage_progress}"
          exit 1
        fi
        if [[ "$AWAIT_DELIVERY" == "1" ]]; then
          delivery_terminal=$(printf "%s" "$body" | jq -r "(.result.delivery // .delivery // {}) | if .terminal == false then 0 elif .terminal == true then 1 else -1 end")
          if [[ "$delivery_terminal" == "0" ]]; then
            if (( waiting_for_delivery_reported == 0 )); then
              printf "job %s SUCCEEDED but delivery is still pending; waiting for Drive+index\\n" "$job_id" >&2
              waiting_for_delivery_reported=1
            fi
            sleep "$6"
            continue
          fi
          delivery_failed=$(printf "%s" "$body" | jq -r "((.result.delivery // .delivery // {}).drive.failed // 0) + ((.result.delivery // .delivery // {}).index.failed // 0)")
          if [[ "$delivery_failed" =~ ^[0-9]+$ ]] && (( delivery_failed > 0 )); then
            printf "%s\\n" "$body" | jq --arg job_id "$job_id" "{job_id: \$job_id, status, delivery: (.result.delivery // .delivery), failure_class: \"delivery_failed\"}"
            exit 1
          fi
        fi
        drive_publication=$(printf "%s" "$body" | jq -r ".drive_publication // \"\"")
        if [[ "$7" == "1" && "$drive_publication" != "published" ]]; then
          if (( waiting_for_drive_reported == 0 )); then
            printf "job %s succeeded; waiting for Drive publication to complete\n" "$job_id" >&2
            waiting_for_drive_reported=1
          fi
          sleep "$6"
          continue
        fi
        # The delivered identity belongs in the terminal summary: before this,
        # the operator had to search the logs (or Drive) for the file id of a
        # 30-minute master (ticket 09).
        printf "%s\n" "$body" | jq --arg job_id "$job_id" \
          "{job_id: \$job_id, status, parent_state: (.result.parent_state // null), current_stage, drive_publication,
            drive_file_id: (.drive_file_id // ([.. | objects | select((.kind? // \"\") == \"final_video\") | .drive_file_id] | map(select(. != null)) | first) // null),
            drive_link: ([.. | objects | select((.kind? // \"\") == \"final_video\") | .drive_link] | map(select(. != null)) | first // null),
            expected: (.result.result.render_metrics.expected // null),
            successful: (.result.result.render_metrics.successful // null),
            failed: (.result.result.render_metrics.failed // null),
            localized_renders: (.result.result.localized_renders | length // 0),
            delivery: (.result.delivery // .delivery // null)}"
        print_timing "$body"
        clear_guard_failure "$guard_file" "$guard_key"
        print_delivery_summary "$body"
        exit 0
        ;;
      FAILED|ERROR|CANCELLED|REJECTED|DEAD_LETTER)
        printf "%s\n" "$body" | jq --arg job_id "$job_id" \
          "{job_id: \$job_id, status, current_stage, error, events: (.events[-10:] // [])}"
        # Timings matter most on failure: they say which phase burned the time
        # before the run died.
        print_timing "$body"
        record_guard_failure "$guard_file" "$guard_key" "$project" "$episode_id" "$job_id" "$payload_sha" "$ack_previous" "$body"
        exit 1
        ;;
    esac
    sleep "$6"
  done
  if (( polling_unavailable == 1 || misses > 0 )); then
    echo "POLLING_UNAVAILABLE job_id=$job_id reason=deadline (JOB_FAILED not inferred; do not resubmit)" >&2
    exit 4
  fi
  echo "timeout in attesa del job $job_id" >&2
  exit 2
' _ "$PAYLOAD" "$PROJECT" "$IDEMPOTENCY_KEY" "$BASE_URL" "$TIMEOUT_SECONDS" "$INTERVAL_SECONDS" "$WAIT_DRIVE_PUBLISHED" "$api_only" "$MANIFEST" "$ACK_PREVIOUS_FAILURE" "$GUARD_STATE_FILE"
}

# Ticket 08: runs in both submit and preflight-only mode, before the API
# preflight/submit, so a duplicate re-run is rejected before any work starts.
check_existing_success "$PROJECT" "$ACK_PROJECT_SUCCESS"

if [[ "${VELOX_PREFLIGHT_ONLY:-0}" == "1" ]]; then
  run_submit_or_preflight 1 || exit $?
  exit 0
fi

# Serializza i submit longform quando richiesto. Non è un limite server-side:
# è una protezione per l'operatore che lancia 3 payload a mano (ticket 16, P1-6).
# La lane server-side resta l'unico limite strutturale; questo evita solo che
# tre submit manuali partano nello stesso secondo mentre si aspetta il deploy.
if [[ "${VELOX_SERIALIZE_LONGFORM:-0}" == "1" ]]; then
  exec 9>"${VELOX_LONGFORM_LOCK:-/tmp/velox-longform.lock}"
  flock -w "${VELOX_LONGFORM_LOCK_WAIT:-1800}" 9 || {
    echo "longform lock occupato: un'altra run è in corso" >&2
    exit 3
  }
fi

run_submit_or_preflight 0
