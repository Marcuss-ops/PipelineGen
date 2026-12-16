#!/usr/bin/env bash
# submit-series-batch.sh — enforce the one-canary rule for multi-episode series.
#
# Usage:
#   scripts/submit-series-batch.sh <payload-dir> <project> [options]
#
# Options:
#   --certification FILE       Canary certification JSON (required before 02..N)
#   --canary-only              Submit only the canary payload and stop
#   --timeout SECONDS          Poll timeout passed to submit-and-poll.sh (default 3600)
#   --key-prefix PREFIX        Idempotency key prefix (default: project name)
#   --ack-previous-failure REASON
#                              Forwarded to submit-and-poll.sh for an acknowledged retry
#   -- EXTRA...                Extra arguments forwarded verbatim to submit-and-poll.sh
#
# Rule (ticket 13 Fase C): after a code deploy or for a new series only the
# canary episode may run. The payloads after the canary (episodes 02..N) are
# unlocked only when a saved certification proves the canary completed with
# manifest, real voice check, ffprobe durations and explicit user approval.
# Environment:
#   VELOX_SUBMIT_BIN           override submit-and-poll.sh (tests)
#   VELOX_PREFLIGHT_ONLY=1     inherited by submit-and-poll.sh (preflight only)
set -Eeuo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
SUBMIT_BIN="${VELOX_SUBMIT_BIN:-$ROOT/scripts/submit-and-poll.sh}"
CERTIFICATION=""
CANARY_ONLY=0
TIMEOUT="${VELOX_SERIES_TIMEOUT_SECONDS:-3600}"
KEY_PREFIX=""
ACK_REASON=""
EXTRA_ARGS=()
POSITIONAL=()

usage() {
  sed -n '2,24p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
}
die() { printf 'submit-series-batch: %s\n' "$*" >&2; exit 2; }

while (( $# > 0 )); do
  case "$1" in
    --certification)
      (( $# >= 2 )) || die "--certification richiede un file"
      CERTIFICATION="$2"; shift 2 ;;
    --certification=*) CERTIFICATION="${1#*=}"; shift ;;
    --canary-only) CANARY_ONLY=1; shift ;;
    --timeout)
      (( $# >= 2 )) || die "--timeout richiede secondi"
      TIMEOUT="$2"; shift 2 ;;
    --timeout=*) TIMEOUT="${1#*=}"; shift ;;
    --key-prefix)
      (( $# >= 2 )) || die "--key-prefix richiede un valore"
      KEY_PREFIX="$2"; shift 2 ;;
    --key-prefix=*) KEY_PREFIX="${1#*=}"; shift ;;
    --ack-previous-failure)
      (( $# >= 2 )) || die "--ack-previous-failure richiede un motivo"
      ACK_REASON="$2"; shift 2 ;;
    --ack-previous-failure=*) ACK_REASON="${1#*=}"; shift ;;
    --) shift; EXTRA_ARGS+=("$@"); break ;;
    -h|--help) usage; exit 0 ;;
    -*) die "opzione sconosciuta: $1" ;;
    *) POSITIONAL+=("$1"); shift ;;
  esac
done

(( ${#POSITIONAL[@]} == 2 )) || { usage >&2; exit 2; }
PAYLOAD_DIR="${POSITIONAL[0]}"
PROJECT="${POSITIONAL[1]}"
[[ -d "$PAYLOAD_DIR" ]] || die "directory payload non trovata: $PAYLOAD_DIR"
[[ "$TIMEOUT" =~ ^[0-9]+$ ]] || die "timeout non valido: $TIMEOUT"
[[ -x "$SUBMIT_BIN" ]] || command -v "$SUBMIT_BIN" >/dev/null 2>&1 || die "submit-and-poll non eseguibile: $SUBMIT_BIN"

PAYLOADS=()
while IFS= read -r payload; do
  [[ -n "$payload" ]] && PAYLOADS+=("$payload")
done < <(find "$PAYLOAD_DIR" -maxdepth 1 -type f -name '*.generate.json' -print | sort)
if (( ${#PAYLOADS[@]} == 0 )); then
  while IFS= read -r payload; do
    [[ -n "$payload" ]] && PAYLOADS+=("$payload")
  done < <(find "$PAYLOAD_DIR" -maxdepth 1 -type f -name '*.json' \
    ! -name 'manifest*.json' ! -name '*certification*.json' ! -name '*summary*.json' -print | sort)
fi
(( ${#PAYLOADS[@]} > 0 )) || die "nessun payload JSON in $PAYLOAD_DIR"

# Locate the canary: the first payload whose filename names ep01/episode-01 or
# canary, otherwise the lexicographically first payload.
CANARY="${PAYLOADS[0]}"
for payload in "${PAYLOADS[@]}"; do
  base="$(basename "$payload" | tr '[:upper:]' '[:lower:]')"
  if [[ "$base" == *ep01* || "$base" == *episode-01* || "$base" == *episode_01* || "$base" == *canary* ]]; then
    CANARY="$payload"
    break
  fi
done
REST=()
for payload in "${PAYLOADS[@]}"; do
  [[ "$payload" == "$CANARY" ]] || REST+=("$payload")
done

validate_certification() {
  local cert="$1"
  [[ -s "$cert" ]] || die "certificazione canarino assente o vuota: $cert"
  command -v jq >/dev/null 2>&1 || die "jq richiesto per validare la certificazione"
  jq -e '
    def hex64: (type == "string") and test("^[0-9a-fA-F]{64}$");
    def positive: (type == "number") and . > 0;
    def av_delta_ok:
      (if (.av_delta_frames == null) then true
       else ((.av_delta_frames | type) == "number") and ((.av_delta_frames | fabs) <= 1)
       end);
    ((.manifest_sha256 // "") | hex64) and
    ((.final_mp4_sha256 // "") | hex64) and
    (((.job_id // "") | tostring | length) > 0) and
    (((.ffprobe.duration_video_s // .duration_video_s) // null) | positive) and
    (((.ffprobe.duration_audio_s // .duration_audio_s) // null) | positive) and
    ((.voice_check == "passed") or (.voice_check.passed == true) or (.voice_profile_check == "passed")) and
    (.user_approved == true) and
    av_delta_ok
  ' "$cert" >/dev/null 2>&1 || die "certificazione canarino non valida: servono job_id, manifest_sha256/final_mp4_sha256 SHA-256, ffprobe.duration_video_s/audio_s > 0, voice_check passed, abs(av_delta_frames)<=1 e user_approved=true ($cert)"
  local cert_job cert_manifest
  cert_job="$(jq -r '.job_id' "$cert")"
  cert_manifest="$(jq -r '.manifest_sha256' "$cert")"
  printf 'certificazione canarino valida: job_id=%s manifest_sha256=%s\n' "$cert_job" "$cert_manifest" >&2
}

if [[ -n "$CERTIFICATION" ]]; then
  validate_certification "$CERTIFICATION"
fi

# Always show the submit-and-poll output so the operator sees the preflight
# verdict, the certified summary and any circuit-breaker message.
run_submit() {
  local payload="$1"
  local stem key
  stem="$(basename "$payload")"
  stem="${stem%.generate.json}"
  stem="${stem%.json}"
  key="${KEY_PREFIX:-$PROJECT}-$stem"
  local -a cmd=("$SUBMIT_BIN" "$payload" "$PROJECT" "$key" "$TIMEOUT")
  if [[ -n "$ACK_REASON" ]]; then
    cmd+=(--ack-previous-failure "$ACK_REASON")
  fi
  if (( ${#EXTRA_ARGS[@]} > 0 )); then
    cmd+=("${EXTRA_ARGS[@]}")
  fi
  printf 'submit-series-batch: submit %s key=%s\n' "$payload" "$key" >&2
  "${cmd[@]}"
}

run_submit "$CANARY"
if (( ${#REST[@]} == 0 )); then
  exit 0
fi
if (( CANARY_ONLY )); then
  printf 'submit-series-batch: canary-only completato; %d episodio/i in attesa di certificazione\n' "${#REST[@]}" >&2
  exit 0
fi
if [[ -z "$CERTIFICATION" ]]; then
  printf 'submit-series-batch: canary inviato; episodi successivi BLOCCATI finche non salvi una certificazione valida e la passi con --certification FILE (manifest+voce+ffprobe+user_approved). Restano %d payload.\n' "${#REST[@]}" >&2
  exit 3
fi

for payload in "${REST[@]}"; do
  run_submit "$payload" || exit $?
done

printf 'submit-series-batch: %d payload inviati incluso il canary certificato\n' "${#PAYLOADS[@]}" >&2
