
> **ARCHIVIATO 2026-12-12** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).
# 03 — `/ready` is 503 on a server that can generate (Drive checks)

Status: RESOLVED via Option A (2026-12-12T10:07Z) — Option B remains optional
Date: 2026-12-12
Area: readiness / health, Drive canary

## Symptom

```bash
curl -sS http://127.0.0.1:8000/ready
```

returns HTTP 503 with failing checks `drive_canary`, `drive_folder`,
`drive_root`, `script_generate`, while:

- `/health` is green and reports the running build,
- `/api/script/preflight` returns `ok:true`,
- `POST /api/script/generate` runs jobs to `SUCCEEDED` (when the payload does
  not need Drive),
- `submit-and-poll.sh` refuses to submit unless
  `VELOX_SKIP_LOCAL_PREFLIGHT=1` is set, because it gates on `/ready`.

Root cause is the same as ticket 01: the Drive client on this host is a DEV
stub and its credentials are unreadable. The readiness probe treats Drive as
mandatory, so a degraded-but-usable server is advertised as not ready.

## Why it matters

- Ops cannot use the normal submit path; everyone has to remember the bypass
  flag, which also disables the local disk/health checks.
- Monitoring alerts on a service that is actually serving.
- `script_generate` readiness is coupled to Drive even for text-only jobs.

## Resolution (step by step)

Pick one of the two directions (they are not exclusive).

### A. Restore Drive (preferred if Drive is part of production)

1. Follow ticket 01 steps 1–3.
2. Confirm the canary alone:
   ```bash
   refactored/scripts/with-velox-media-env refactored/bin/admin drive-canary
   ```
   (or the canary subcommand wired in `cmd/admin/internal/drive`).
3. `curl /ready` must return 200 and omit the `drive_*` failures.

### B. Make readiness represent actual capability

1. Split the probe into *required* and *degraded* checks: Drive-dependent
   checks must not fail the whole endpoint when the deployment declares itself
   Drive-less (for example an explicit `PIPELINEGEN_MEDIA_DRIVE_MODE=disabled`
   or a configured `drive.enabled=false`).
2. Keep `/ready` 503 only for checks that make generation *incorrect*: database,
   CAS, worker leases, object store for the final handoff.
3. Surface the Drive failures in a `degraded` list that `/ready` returns with
   200, and keep them in metrics/alerting.
4. `submit-and-poll.sh` must consume the same contract: skip only the degraded
   checks, never all of them.
5. Add a regression test for both modes (Drive enabled/disabled) around the
   readiness aggregator.

## Resolution (Option A, verified)

Drive credentials were restored (`/home/pierone/.config/velox/token.json`,
readable by `pierone`), the service restarted and `/ready` now returns 200:

```text
drive_canary      ok:true  folder=1t_Szw00QTlWc3Oa69hUQ65VXf_a7qxcD read_only:true
drive_credentials ok:true  credentials_found:true
drive_folder      ok:true  accessible:true
drive_root        ok:true  folder_id=1t_Szw00QTlWc3Oa69hUQ65VXf_a7qxcD
script_generate   ok:true  (drive, drive_folder, drive_publisher, route, db, jobs all ok)
```

`VELOX_SKIP_LOCAL_PREFLIGHT=1` is no longer required on this host.

### Readiness semantics (current contract)

Every check returned by `/ready` is **required**: any `ok:false` yields 503,
and `submit-and-poll.sh` treats a non-200 `/ready` as a hard stop. There is no
`degraded` list yet; Option B (splitting required from degraded, gating on a
`drive.enabled=false` declaration) is a product decision and remains an
optional follow-up, not a defect of this host.

## Acceptance criteria

- [x] `/ready` semantics documented (required vs degraded): the endpoint has
      only required checks today; documented above.
- [x] On this host `/ready` is 200 with Drive working; no bypass flag needed.
- [x] `submit-and-poll.sh` still refuses to submit when a *required* check
      fails (unchanged: it gates on `/ready` HTTP 200).
