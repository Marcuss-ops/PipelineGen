#!/usr/bin/env bash
# Esegue il batch Garlasco un video alla volta.
#
# Regola del repo (internal/capabilities/assets/youtube/AGENTS.md): un video =
# un job, `exists` prima, e nessun job successivo finché il precedente non è
# terminale e verificato. Questo script applica la regola in modo meccanico:
#
#   1. attende il job già in corso (Garofano) e lo verifica;
#   2. per ogni video della coda: build payload dalla spec, submit, poll fino
#      allo stato terminale, verifica `requested = processed + skipped + failed`
#      con `failed = 0` e un drive_link per ogni elemento;
#   3. al primo fallimento si ferma e lascia la coda intatta.
#
# Log: ops/jobs/garlasco_20261204/queue.log (una riga per evento/poll).
set -Eeuo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"
JOBDIR="${ROOT}/ops/jobs/garlasco_20261204"
# Il runner usa scripts/with-velox-auth con path relativo alla radice.
cd "${ROOT}"
BASE_URL="${VELOX_BASE_URL:-http://127.0.0.1:8000}"
LOG="${JOBDIR}/queue.log"
POLL_INTERVAL="${VELOX_POLL_INTERVAL_SECONDS:-20}"
TERMINAL="SUCCEEDED FAILED CANCELLED"

log() { printf '%s %s\n' "$(date -u +%H:%M:%S)" "$*" | tee -a "${LOG}"; }

api() {
  # api METHOD PATH → body
  scripts/with-velox-auth bash -c \
    "curl -sS -m 30 -X '$1' '${BASE_URL}$2' -H \"X-Velox-Admin-Token: \$VELOX_ADMIN_TOKEN\" ${3:+-H 'Content-Type: application/json' --data-binary @$3}"
}

job_state() {
  api GET "/api/jobs/$1" | python3 -c 'import json,sys; j=json.load(sys.stdin); j=j.get("job",j); print(j.get("status"), j.get("progress"))'
}

verify_job() {
  # verify_job JOB_ID → 0 se il risultato è completo e pubblicato
  local job_id="$1"
  api GET "/api/jobs/${job_id}/full" | python3 -c '
import json, sys
d = json.load(sys.stdin)
j = d.get("job", d)
res = j.get("result") or {}
stats = res.get("stats") or {}
items = res.get("items") or []
req = stats.get("requested", 0)
proc = stats.get("processed", 0)
skip = stats.get("skipped", 0)
fail = stats.get("failed", 0)
missing = [i for i in items if not (i.get("drive_link") or i.get("drive_file_id"))]
print("stats", stats, "items", len(items), "senza_drive", len(missing))
ok = (
    j.get("status") == "SUCCEEDED"
    and req == proc + skip + fail
    and fail == 0
    and not missing
)
sys.exit(0 if ok else 1)
'
}

wait_terminal() {
  # wait_terminal JOB_ID [MAX_SECONDS] → stampa lo stato finale
  local job_id="$1" deadline=$(( $(date +%s) + ${2:-5400} )) state progress
  while :; do
    read -r state progress < <(job_state "${job_id}")
    log "poll ${job_id} ${state} ${progress}"
    case " ${TERMINAL} " in *" ${state} "*) printf '%s %s\n' "${state}" "${progress}"; return 0 ;; esac
    (( $(date +%s) < deadline )) || { log "timeout ${job_id}"; return 1; }
    sleep "${POLL_INTERVAL}"
  done
}

process_video() {
  # process_video VIDEO_ID SPEC EXISTING_JOB
  #
  # Riavviabile: il job id e il marker di verifica stanno in file, così un
  # runner terminato a metà non ricrea un secondo job per lo stesso video.
  local video_id="$1" spec="$2" existing="${3:-}"
  local payload="${JOBDIR}/payload.${video_id}.json"
  local submission="${JOBDIR}/submission.${video_id}.json"
  local jobfile="${JOBDIR}/job.${video_id}.id"
  local verified="${JOBDIR}/verified.${video_id}"

  if [[ -f "${verified}" ]]; then
    log "skip ${video_id}: già verificato ($(cat "${verified}"))"
    return 0
  fi

  python3 "${JOBDIR}/build_payload.py" "${spec}" "${payload}" >/dev/null

  local job_id="${existing}"
  [[ -n "${job_id}" ]] || {
    [[ -f "${jobfile}" ]] && job_id="$(cat "${jobfile}")"
  }
  if [[ -z "${job_id}" ]]; then
    api POST /api/clips/process "${payload}" > "${submission}"
    job_id=$(python3 -c 'import json,sys; d=json.load(open(sys.argv[1])); print((d.get("job_id") or {}).get("id",""))' "${submission}")
    [[ -n "${job_id}" ]] || { log "submit ${video_id}: nessun job_id"; return 1; }
    printf '%s' "${job_id}" > "${jobfile}"
    log "submitted ${video_id} ${job_id}"
  else
    log "reuse ${video_id} ${job_id}"
  fi

  wait_terminal "${job_id}" "${VELOX_QUEUE_TIMEOUT_SECONDS:-5400}" >/dev/null || {
    log "verify ${video_id}: job non terminale"; return 1
  }
  if ! out=$(verify_job "${job_id}" 2>&1); then
    log "verify ${video_id} ${job_id}: INCOMPLETO ${out}"; return 1
  fi
  printf '%s' "${job_id}" > "${verified}"
  log "verified ${video_id} ${job_id} ${out}"
}

main() {
  [[ -f "${LOG}" ]] || : > "${LOG}"
  log "start queue"

  # Garofano è già in corso: prima di tutto lo si verifica.
  process_video "-B-la8C38wQ" "${JOBDIR}/spec.-B-la8C38wQ.json" "job_1796375784379300465_57aac56f"

  for video_id in NdB8KgQKaFs pLsA_6A4-Qc 8Ihn75nfdKs dW8uI3LhrMg ub_tFfgLZ7Y; do
    process_video "${video_id}" "${JOBDIR}/spec.${video_id}.json"
  done

  log "queue completed"
}

main "$@"
