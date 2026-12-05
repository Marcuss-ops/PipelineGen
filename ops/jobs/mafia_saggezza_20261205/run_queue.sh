#!/usr/bin/env bash
# Ingest Mafia/Saggezza — un video = un job, verifica terminale prima del next.
#
# Regola del repo (internal/capabilities/assets/youtube/AGENTS.md):
#   1. payload di UN solo video;
#   2. `GET /api/clips/exists` prima dell'enqueue;
#   3. un solo POST /api/clips/process, poi poll di /api/jobs/{id}/full;
#   4. il video successivo parte solo dopo SUCCEEDED + stats coerenti +
#      drive_file_id/drive_link su ogni item;
#   5. nessun retry alla cieca e nessun job duplicato.
#
# Riavviabile: job id e marker di verifica stanno in file.
set -Eeuo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../.." && pwd)"
JOBDIR="${ROOT}/ops/jobs/mafia_saggezza_20261205"
cd "${ROOT}"
BASE_URL="${VELOX_BASE_URL:-http://127.0.0.1:8000}"
LOG="${JOBDIR}/queue.log"
POLL_INTERVAL="${VELOX_POLL_INTERVAL_SECONDS:-20}"
TERMINAL="SUCCEEDED FAILED CANCELLED"

log() { printf '%s %s\n' "$(date -u +%H:%M:%S)" "$*" | tee -a "${LOG}"; }

api() {
  # api METHOD PATH [PAYLOAD_FILE] → body
  scripts/with-velox-auth bash -c \
    "curl -sS -m 60 -X '$1' '${BASE_URL}$2' -H \"X-Velox-Admin-Token: \$VELOX_ADMIN_TOKEN\" ${3:+-H 'Content-Type: application/json' --data-binary @$3}"
}

job_state() {
  api GET "/api/jobs/$1" | python3 -c 'import json,sys; d=json.load(sys.stdin); j=d.get("job",d); print(j.get("status"), j.get("progress"))'
}

probe_exists() {
  local url="$1"
  api GET "/api/clips/exists?url=${url}" | python3 -c '
import json,sys
d=json.load(sys.stdin)
print("true" if d.get("exists") else "false", d.get("clip_id",""))
'
}

verify_job() {
  # verify_job JOB_ID → 0 se completo e pubblicato
  local job_id="$1"
  api GET "/api/jobs/${job_id}/full" | python3 -c '
import json,sys
d=json.load(sys.stdin)
j=d.get("job",d)
res=j.get("result") or {}
if isinstance(res,str):
    res=json.loads(res)
stats=res.get("stats") or {}
items=res.get("items") or []
req=stats.get("requested",0); proc=stats.get("processed",0)
skip=stats.get("skipped",0); fail=stats.get("failed",0)
missing=[i for i in items if not (i.get("drive_link") or i.get("drive_file_id"))]
failed=[i for i in items if str(i.get("status","")).lower()=="failed"]
text_missing=[i for i in items if i.get("status")=="processed_but_text_missing"]
print("stats",stats,"items",len(items),"senza_drive",len(missing),"failed",len(failed),"text_missing",len(text_missing))
ok=(j.get("status")=="SUCCEEDED" and req==proc+skip+fail and fail==0 and not missing and not failed)
sys.exit(0 if ok else 1)
'
}

wait_terminal() {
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
  local video_id="$1"
  local payload="${JOBDIR}/payload.${video_id}.json"
  local submission="${JOBDIR}/submission.${video_id}.json"
  local jobfile="${JOBDIR}/job.${video_id}.id"
  local verified="${JOBDIR}/verified.${video_id}"
  local url="https://www.youtube.com/watch?v=${video_id}"

  if [[ -f "${verified}" ]]; then
    log "skip ${video_id}: già verificato ($(cat "${verified}"))"
    return 0
  fi

  local job_id=""
  [[ -f "${jobfile}" ]] && job_id="$(cat "${jobfile}")"

  if [[ -z "${job_id}" ]]; then
    read -r exists clip_id < <(probe_exists "${url}")
    if [[ "${exists}" == "true" ]]; then
      log "skip ${video_id}: exists=true clip_id=${clip_id} (verificare a mano, nessun nuovo job)"
      return 1
    fi
    log "exists ${video_id}: false"
    api POST /api/clips/process "${payload}" > "${submission}"
    job_id=$(python3 - "${submission}" <<'PY'
import json,sys
d=json.load(open(sys.argv[1]))
jid=d.get("job_id")
if isinstance(jid,dict): jid=jid.get("id","")
print(jid or "")
PY
)
    [[ -n "${job_id}" ]] || { log "submit ${video_id}: nessun job_id (${submission})"; return 1; }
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
  log "start queue (dest Clips/Saggezza/Mafia 1OL17zOidQ-2o0WLXfXyEVBn_uGrsKp99)"
  python3 "${JOBDIR}/build_payloads.py" | tee -a "${LOG}"
  if [[ -f "${JOBDIR}/build_payloads_batch2.py" ]]; then
    python3 "${JOBDIR}/build_payloads_batch2.py" | tee -a "${LOG}"
  fi

  # Con argomenti processa solo quelli; senza argomenti rifà il primo batch
  # (i marker verified.* saltano comunque i video già completati).
  local videos=("$@")
  if [[ ${#videos[@]} -eq 0 ]]; then
    videos=(0hQRF2jXjOA qzVsTXQveN8 w83j2bzCZ0Q zFwhy16WEDg)
  fi
  # Shortest first: fail fast on tooling before the long interviews.
  for video_id in "${videos[@]}"; do
    process_video "${video_id}"
  done
  log "queue completed"
}

main "$@"
