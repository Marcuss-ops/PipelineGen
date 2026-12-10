#!/usr/bin/env bash
# scripts/preflight-e2e.sh — canonical E2E dependency gate with full matrix.
#
# Builds a structured dependency matrix covering every dimension required
# for a reproducible benchmark. A benchmark MUST NOT proceed until all
# required checks are PASS. Read-only: never starts services, edits
# databases, or repairs the environment.
#
# Matrix categories:
#   1. Repository    — git state, config, migrations
#   2. Binaries      — server, worker, Rust muscles, Chronon
#   3. Storage       — primary DB, observability DB
#   4. Services      — /health, /ready, worker registration, Ollama
#   5. Pipeline      — asset materialization, Chronon render, Drive write
#   6. Tools         — ffmpeg, yt-dlp
#
# Usage:
#   scripts/preflight-e2e.sh
#   PREFLIGHT_REQUIRE_DRIVE=1 scripts/preflight-e2e.sh
#   PREFLIGHT_REQUIRE_CHRONON=1 scripts/preflight-e2e.sh
#   PREFLIGHT_FINGERPRINT_FILE=out/fp.json scripts/preflight-e2e.sh
#
# Exit codes: 0 all checks pass; 1 one or more checks fail; 2 setup error.
set -Eeuo pipefail

# ── Resolve paths ──────────────────────────────────────────────────────────
ROOT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
# shellcheck source=scripts/lib/canonical_db_path.sh
source "$ROOT_DIR/scripts/lib/canonical_db_path.sh"

BASE_URL="${PREFLIGHT_BASE_URL:-http://127.0.0.1:${VELOX_PORT:-8000}}"
OLLAMA_URL="${PREFLIGHT_OLLAMA_URL:-${OLLAMA_URL:-http://127.0.0.1:11434}}"
CHRONON_URL="${PREFLIGHT_CHRONON_URL:-${CHRONON_URL:-}}"
DB_PATH="$(canonical_primary_db_path "$ROOT_DIR")"
REQUIRE_DRIVE="${PREFLIGHT_REQUIRE_DRIVE:-0}"
REQUIRE_CHRONON="${PREFLIGHT_REQUIRE_CHRONON:-0}"
HTTP_TIMEOUT="${PREFLIGHT_HTTP_TIMEOUT_SECONDS:-5}"

# ── Environment fingerprint (capture once) ─────────────────────────────────
FINGERPRINT_FILE="${PREFLIGHT_FINGERPRINT_FILE:-}"
if [[ -n "$FINGERPRINT_FILE" ]]; then
    SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
    if [[ -x "$SCRIPT_DIR/bench/capture-fingerprint.sh" ]]; then
        PREFLIGHT_BASE_URL="$BASE_URL" \
 \
            bash "$SCRIPT_DIR/bench/capture-fingerprint.sh" > "$FINGERPRINT_FILE" 2>/dev/null || true
    else
        {
            echo "preflight_ts=$(date -u +%Y-%m-%dT%H:%M:%SZ)"
            echo "git_sha=$(git -C "$ROOT_DIR" rev-parse HEAD 2>/dev/null || echo unknown)"
            echo "git_branch=$(git -C "$ROOT_DIR" symbolic-ref --quiet --short HEAD 2>/dev/null || echo detached)"
            echo "config_sha=$(sha256sum "$ROOT_DIR/config.yaml" 2>/dev/null | cut -d' ' -f1 || echo absent)"
            echo "db_sha=$(sha256sum "${DB_PATH}" 2>/dev/null | cut -d' ' -f1 || echo absent)"
        } > "$FINGERPRINT_FILE"
    fi
fi

# ── Setup validation ───────────────────────────────────────────────────────
if [[ ! "$BASE_URL" =~ ^https?://[^[:space:]]+$ ]]; then
    printf 'preflight setup error: invalid service URL\n' >&2
    exit 2
fi
if ! command -v curl >/dev/null 2>&1; then
    printf 'preflight setup error: curl is required\n' >&2
    exit 2
fi
if [[ "${PREFLIGHT_REQUIRE_MAIN:-1}" == "1" ]] && command -v git >/dev/null 2>&1; then
    branch="$(git -C "$ROOT_DIR" symbolic-ref --quiet --short HEAD 2>/dev/null || true)"
    if [[ "$branch" != "main" ]]; then
        printf 'preflight setup error: checkout must be on branch main (got %s)\n' "${branch:-detached}" >&2
        exit 1
    fi
fi

# ── Matrix engine ──────────────────────────────────────────────────────────
failures=0
total=0
pass_count=0
skip_count=0

check() {
    local label="$1"; shift
    total=$((total + 1))
    if "$@" >/dev/null 2>&1; then
        printf '  %-32s PASS\n' "$label"
        pass_count=$((pass_count + 1))
    else
        printf '  %-32s FAIL\n' "$label"
        failures=$((failures + 1))
    fi
}

skip() {
    local label="$1"; shift
    total=$((total + 1))
    if "$@" >/dev/null 2>&1; then
        printf '  %-32s PASS\n' "$label"
        pass_count=$((pass_count + 1))
    else
        printf '  %-32s SKIP\n' "$label"
        skip_count=$((skip_count + 1))
    fi
}

# ── Check functions ────────────────────────────────────────────────────────

# Category 1: Repository
check_git() {
    command -v git >/dev/null 2>&1 && [[ "$(git -C "$ROOT_DIR" symbolic-ref --quiet --short HEAD 2>/dev/null)" == "main" ]]
}
check_config() {
    [[ -f "$ROOT_DIR/config.yaml" && -r "$ROOT_DIR/config.yaml" ]]
}
check_migrations() {
    [[ -d "$ROOT_DIR/migrations/sqlite" ]] && compgen -G "$ROOT_DIR/migrations/sqlite/*.sql" >/dev/null
}

# Category 2: Binaries
check_server_binary() {
    [[ -x "$ROOT_DIR/bin/pipelinegen" ]]
}
check_worker_binary() {
    [[ -x "$ROOT_DIR/bin/pipelinegen-worker" || -x "$ROOT_DIR/bin/pipelinegen" ]]
}
check_rust_binary() {
    [[ -x "$ROOT_DIR/bin/pipelinegen-muscles" ]]
}
check_chronon_binary() {
    local chronon_bin=""
    for candidate in \
        "$ROOT_DIR/Chronon3d/.tmp/chronon-builds/native-verify/apps/chronon3d_cli/chronon3d_cli" \
        "/opt/chronon3d/bin/chronon3d_cli" \
        "$ROOT_DIR/bin/chronon3d_cli" \
        "${CHRONON_RENDER_BIN:-}"; do
        if [[ -n "$candidate" && -x "$candidate" ]]; then
            chronon_bin="$candidate"
            break
        fi
    done
    [[ -n "$chronon_bin" ]]
}

# Category 3: Storage
check_primary_db() {
    DB_PATH="$(canonical_primary_db_path "$ROOT_DIR")"
    [[ -f "$DB_PATH" ]] || return 1
    command -v sqlite3 >/dev/null 2>&1 && sqlite3 -readonly "$DB_PATH" 'PRAGMA integrity_check;' | grep -qx 'ok'
}
check_observability_db() {
    local obs_db="${PREFLIGHT_OBS_DB_PATH:-$ROOT_DIR/data/observability/api_requests.db.sqlite}"
    [[ -f "$obs_db" ]] || return 1
    command -v sqlite3 >/dev/null 2>&1 && sqlite3 -readonly "$obs_db" 'PRAGMA integrity_check;' | grep -qx 'ok'
}
# Category 4: Services
check_server_health() {
    local code
    code=$(curl -fsS --max-time "$HTTP_TIMEOUT" -o /dev/null -w '%{http_code}' "${BASE_URL%/}/health" 2>/dev/null || echo "000")
    [[ "$code" == "200" ]]
}
check_server_ready() {
    local code
    code=$(curl -fsS --max-time "$HTTP_TIMEOUT" -o /dev/null -w '%{http_code}' "${BASE_URL%/}/ready" 2>/dev/null || echo "000")
    [[ "$code" == "200" ]]
}
# service_mode prints the running server mode ("all", "worker", ...) from
# /health. Empty when the payload is unavailable.
service_mode() {
    curl -fsS --max-time "$HTTP_TIMEOUT" "${BASE_URL%/}/health" 2>/dev/null \
        | python3 -c 'import sys,json; print(((json.load(sys.stdin).get("build") or {}).get("mode") or ""))' 2>/dev/null
}

check_worker_registration() {
    # 2026-12-10: this check used to GET /api/workers, a route that does not
    # exist. The worker broker is mounted on the INTERNAL prefix
    # (POST /internal/workers/register, /internal/workers/heartbeat), so the
    # request always returned 404 and the gate failed on a healthy host.
    #
    # mode=all executes jobs in-process: there is no separate worker to
    # register, so the check is a PASS by construction. In any other mode the
    # canonical truth is the broker-owned worker_nodes table (fresh heartbeat
    # + non-empty capabilities), not an HTTP route that was never exposed.
    if [[ "$(service_mode)" == "all" ]]; then
        return 0
    fi
    sqlite3 "$DB_PATH" "
        SELECT COUNT(*) FROM worker_nodes
        WHERE status = 'active'
          AND capabilities_json NOT IN ('', '[]', '{}')
          AND last_seen_at >= datetime('now', '-2 minutes');
    " 2>/dev/null | grep -qv '^0$'
}
check_worker_capabilities() {
    # Alias: same as registration but checks the capabilities field exists
    check_worker_registration
}
check_ollama() {
    local code
    code=$(curl -fsS --max-time "$HTTP_TIMEOUT" -o /dev/null -w '%{http_code}' "${OLLAMA_URL%/}/api/tags" 2>/dev/null || echo "000")
    [[ "$code" == "200" ]]
}
check_chronon_service() {
    [[ -n "$CHRONON_URL" ]] || return 1
    local code
    code=$(curl -fsS --max-time "$HTTP_TIMEOUT" -o /dev/null -w '%{http_code}' "${CHRONON_URL%/}/health" 2>/dev/null || echo "000")
    [[ "$code" == "200" ]]
}

# Category 5: Pipeline
check_asset_materialization() {
    # Verify the materializer package is wired and the scratch directory
    # exists (or can be created). This is a static check — the actual
    # materialization test happens during benchmark execution.
    [[ -d "$ROOT_DIR/data" ]] || mkdir -p "$ROOT_DIR/data"
    local scratch="${ROOT_DIR}/data/scratch"
    [[ -d "$scratch" ]] || mkdir -p "$scratch"
    # Verify the materializer Go source exists (compiled into the binary)
    [[ -f "$ROOT_DIR/internal/platform/drive/materializer.go" ]]
}
check_drive_credentials() {
    [[ "$REQUIRE_DRIVE" == "1" ]] || return 1
    [[ -n "${VELOX_ADMIN_TOKEN:-}" ]] || return 1
}
check_drive_artifact_canary() {
    [[ "$REQUIRE_DRIVE" == "1" ]] || return 1
    [[ -x "$ROOT_DIR/scripts/drive-artifact-canary.sh" ]] || return 1
    DRIVE_CANARY_BASE_URL="$BASE_URL" \
    DRIVE_CANARY_FOLDER_ID="${PREFLIGHT_DRIVE_FOLDER_ID:-}" \
        bash "$ROOT_DIR/scripts/drive-artifact-canary.sh"
}
check_chronon_render_binary() {
    # Check that the Chronon render binary exists AND is executable.
    # This is distinct from the Chronon service check — the binary
    # is called directly by the worker for clip rendering.
    check_chronon_binary
}

# Category 6: Tools
check_ffmpeg() {
    local bin="${FFMPEG_PATH:-ffmpeg}"
    command -v "$bin" >/dev/null 2>&1 || return 1
    "$bin" -version >/dev/null 2>&1 || return 1
    # Ticket 05: the cut-muxing consumer is yt-dlp, not the Go/Rust cutter.
    # Refuse the 7.0.2-static build ONLY for that consumer; it is the canonical
    # cutter build but segfaults (SIGSEGV, exit -11) on HLS section cuts.
    local ytdlp_ffmpeg="${YTDLP_FFMPEG_PATH:-}"
    if [[ -n "$ytdlp_ffmpeg" ]] && "$ytdlp_ffmpeg" -version 2>/dev/null | head -n1 | grep -q '7\.0\.2-static'; then
        echo "  yt-dlp's ffmpeg (YTDLP_FFMPEG_PATH=$ytdlp_ffmpeg) is the 7.0.2-static build that segfaults on section cuts; use /usr/bin/ffmpeg" >&2
        return 1
    fi
}
check_ytdlp() {
    # Ticket 04: validate the CONFIGURED binary (the wrapper in production),
    # not whichever bare yt-dlp PATH happens to expose.
    local bin="${YTDLP_PATH:-yt-dlp}"
    local min="${PIPELINEGEN_YTDLP_MIN_VERSION:-2026.12.08}"
    command -v "$bin" >/dev/null 2>&1 || return 1
    local ver
    ver="$("$bin" --version 2>/dev/null)" || return 1
    [[ -n "$ver" ]] || return 1
    local oldest
    oldest="$(printf '%s\n%s\n' "$min" "$ver" | sort -V | head -n1)"
    [[ "$oldest" == "$min" ]]
}

# ── Run matrix ─────────────────────────────────────────────────────────────
echo ""
echo "════════════════════════════════════════════════════════════════"
echo "  PIPELINEGEN E2E PREFLIGHT — DEPENDENCY MATRIX"
echo "════════════════════════════════════════════════════════════════"
echo "  Base URL: $BASE_URL"
echo ""

echo "── 1. Repository ──────────────────────────────────────────────"
check 'Git branch is main'            check_git
check 'Config.yaml readable'          check_config
check 'SQLite migrations present'     check_migrations
echo ""

echo "── 2. Binaries ───────────────────────────────────────────────"
check 'Server binary (pipelinegen)'   check_server_binary
check 'Worker binary'                 check_worker_binary
check 'Rust binary (muscles)'         check_rust_binary
skip  'Chronon binary (3d renderer)'  check_chronon_binary
echo ""

echo "── 3. Storage ────────────────────────────────────────────────"
check 'Primary SQLite integrity'      check_primary_db
skip  'Observability SQLite'          check_observability_db
echo ""

echo "── 4. Services ───────────────────────────────────────────────"
check 'PipelineGen /health'           check_server_health
check 'PipelineGen /ready'            check_server_ready
check 'Worker registered'             check_worker_registration
check 'Worker capabilities set'       check_worker_capabilities
check 'Ollama reachable'              check_ollama
if [[ -n "$CHRONON_URL" || "$REQUIRE_CHRONON" == "1" ]]; then
    check 'Chronon service'           check_chronon_service
else
    printf '  %-32s SKIP\n' 'Chronon service'
    skip_count=$((skip_count + 1))
    total=$((total + 1))
fi
echo ""

echo "── 5. Pipeline ───────────────────────────────────────────────"
check 'Asset materializer ready'      check_asset_materialization
skip  'Chronon render binary'         check_chronon_render_binary
if [[ "$REQUIRE_DRIVE" == "1" ]]; then
    check 'Drive credentials'         check_drive_credentials
    check 'Drive artifact canary'     check_drive_artifact_canary
else
    printf '  %-32s SKIP\n' 'Drive credentials'
    printf '  %-32s SKIP\n' 'Drive artifact canary'
    skip_count=$((skip_count + 2))
    total=$((total + 2))
fi
echo ""

echo "── 6. Tools ──────────────────────────────────────────────────"
check 'ffmpeg'                        check_ffmpeg
check 'yt-dlp'                        check_ytdlp
echo ""

# ── Summary ────────────────────────────────────────────────────────────────
echo "════════════════════════════════════════════════════════════════"
printf "  Total: %d  PASS: %d  FAIL: %d  SKIP: %d\n" "$total" "$pass_count" "$failures" "$skip_count"

if (( failures > 0 )); then
    printf "  ❌ ENVIRONMENT NOT READY: %d check(s) failed\n" "$failures" >&2
    echo "════════════════════════════════════════════════════════════════"
    exit 1
fi

printf "  ✅ ENVIRONMENT READY\n"
echo "════════════════════════════════════════════════════════════════"

# ── Capture fingerprint on success ─────────────────────────────────────────
if [[ -n "$FINGERPRINT_FILE" ]]; then
    echo ""
    echo "  Fingerprint: $FINGERPRINT_FILE"
fi

exit 0
