# Observability failure and cost report

`admin failure-denominators` is the read-only operational report for terminal
job attempts. It reads `job_attempts` and `run_observability` from the
observability database, and falls back to the immutable `jobs.payload_json`
when a handler did not persist request metadata in `workflow_payload_json`.

```bash
admin failure-denominators
admin failure-denominators --job-type script.generate --since 2026-12-01T00:00:00Z
admin failure-denominators --job-type asset.text.materialize --limit 5000
```

`--since` and `--until` are inclusive RFC3339 timestamps. `--limit` limits
attempt rows after ordering by job and attempt ordinal; use no limit for a
complete reporting window. The command emits JSON and does not mutate data.

The same report is available through the admin-token protected endpoint:

```text
GET /api/admin/performance/failure-denominators?limit=5000&job_type=asset.text.materialize&since=2026-12-01T00:00:00Z
```

The HTTP endpoint requires `limit` in `[1, 100000]`; `job_type`, `since`, and
`until` are optional. Time filters are inclusive RFC3339 timestamps. The
response is the versioned report JSON. Use a limit large enough for the full
window when calculating rates; a limited response is a bounded sample, not a
complete denominator.

## Denominator and dashboard contract

Use the two rates separately:

| JSON field | Numerator | Denominator | Use |
|---|---|---|---|
| `per_attempt.failure_rate_pct` | failed or abandoned terminal attempts | all terminal attempts | worker/provider reliability, including retry cost |
| `per_unique_job.failure_rate_pct` | jobs whose latest terminal outcome failed or was abandoned, with any prior success taking precedence | distinct jobs with at least one terminal attempt | user-request outcome rate |

Running, queued, and otherwise nonterminal rows are reported as excluded. A
retry contributes a new attempt but only one logical job. `causes` carries both
attempt and unique-job counts and percentages; dashboard panels must choose one
denominator and label it explicitly. Cancellation is reported separately and
is not classified as failure.

`en_only_cost` uses the latest terminal attempt once per unique job, only when
the requested target-language set is exactly `["en"]`. It reports measured
wall/audio/TTS/render work; absent fields remain zero and are not estimates.
Materialization requests use `target_languages`, and batched payloads are
classified as EN-only only when every item requests exactly English.

`gpu_bandwidth.measured` is true only when at least two valid PCIe counter
samples cover a positive time window. `mbps` is omitted otherwise. Logical
render units are shown separately and must never be presented as physical
bandwidth.

## Quality gates and limits

- Reconcile row totals against `job_attempts` for the same job-type and time
  filters; terminal attempt counts must equal the report's terminal rows.
- Confirm every unique job contributes at most once, regardless of retries.
- Confirm cause percentages use the denominator named by the corresponding
  field and sum to no more than 100% (unclassified causes are retained).
- Keep cancelled, in-progress, and missing-metadata rows visible as separate
  conditions; do not silently fold them into failure or cost.
- Compare measured wall time with stage/operation timing only when report
  schema versions and requested workloads are compatible.
- Do not claim speedup, FPS, or end-to-end savings from these aggregates. A/B
  performance claims require matched cold/warm runs, hardware/config identity,
  quality gates, and at least three production-shaped repetitions.

Report envelope version: `FailureDenominatorSchemaVersion`. Run rows use
`RunReportSchemaVersion`; old rows without `schema_version` decode as version
1, while unknown future versions fail closed.
