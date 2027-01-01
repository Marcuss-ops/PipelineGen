# 14 — Infrastructure failures do not spend the payload retry budget

Status: FIXED IN SOURCE — verification/deploy/relaunch pending

## Observed failure

The Garlasco Stasi and Sempio jobs failed during `RENDERING_VIDEO` because the
Chronon render pool lost IPC endpoints, left jobs prepared without frames, and
reported a localized-render workspace ownership collision. Their durable job
rows were `FAILED`. A later retry with the unchanged, already-preflighted
payload was rejected by `DUPLICATE_RETRY_LIMIT` before submission.

The retry guard counted all failed rows as deterministic payload failures. The
editorial payload cannot repair a missing socket, a prepared render stall, or a
workspace claimed by another worker, so the existing gate prevented a valid
infrastructure retry while claiming that the payload should change.

## Structural fix

- `internal/platform/sqlite/jobs/recent_submits.go` now reads the persisted job
  error and marks only known render infrastructure signatures: endpoint
  unavailable, prepared/IPC stalls, IPC dial failures, and worker workspace
  ownership collisions.
- `internal/app/wiring/scriptpreflight/recent_failed_submits.go` carries that
  classification through the capability port.
- `internal/capabilities/script/preflight_duplicate_retry.go` uses the unified
  submission ledger in preflight and submit. Infrastructure failures remain
  visible in the ledger but do not consume the deterministic same-payload
  budget. Unclassified and content/contract failures still count, preserving
  the retry cap and fail-closed behavior.
- Tests cover infrastructure signatures, deterministic retry exhaustion, and
  the unified preflight/submit path.

## Acceptance criteria

- Two same-payload render infrastructure failures do not block a retry.
- Two same-payload deterministic failures still block a third attempt.
- Active and succeeded same-payload jobs remain blocked.
- SQLite, capability, and adapter package tests pass.
- Deploy the new binary, preflight the unchanged Stasi/Sempio payloads, then
  relaunch both and record their job IDs/statuses here.

## Verification

- `go test ./internal/capabilities/script ./internal/platform/sqlite/jobs ./internal/app/wiring/scriptpreflight` — passed.
- Deployment and live retry remain pending while Soldi and Generale jobs from
  the previous live build are still running.
