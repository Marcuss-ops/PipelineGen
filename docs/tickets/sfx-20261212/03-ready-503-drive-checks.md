# 03 — `/ready` is 503 on a server that can generate (Drive checks)

Status: OPEN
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

## Acceptance criteria

- [ ] `/ready` semantics documented (required vs degraded).
- [ ] On this host, either `/ready` is 200 with Drive working, or 200 with an
      explicit `degraded` list and no bypass flag needed.
- [ ] `submit-and-poll.sh` still refuses to submit when a *required* check
      fails.
