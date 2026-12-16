package sqlite

import "time"

// DefaultRetentionOps is the canonical retention plan the system.cleanup job
// applies to every SQLite plane. A plan is a union: tables owned by another
// plane are reported as skipped, not as an error, so the same ops can run
// against jobs, observability and media.
//
// Windows:
//   - job_registry_metrics: 7 days (same tables the `admin db retention`
//     timer prunes, so retiring that timer cannot leave them unbounded);
//   - job_registry_events: 7 days (operational telemetry; 1.298 MB/day of
//     payload copies before the slim-event fix);
//   - job_payloads: 30 days, terminal jobs only (an old queued/running job
//     must keep its request body);
//   - dead_letter_jobs: 14 days;
//   - outbox_events: 7 days, completed only (a pending event is never lost);
//   - job_events: 7 days, progress AND deferral events (lifecycle/error events
//     stay; job_deferred grew unbounded at 17.496 rows/day);
//   - job_steps: 14 days;
//   - job_results: 14 days, terminal jobs only, newest row per job kept;
//   - run_observability: 5 days (children cascade, including
//     run_artifact_checkpoints and run_artifact_observations);
//   - run_report_snapshots: 3 days;
//   - resource_observations / render_attempt_analytics: 7 days;
//   - run_resource_samples / run_resource_aggregates / run_resource_reports:
//     7 days (the resource reporter writes them per run, and until now only
//     the unused ApplyResourceRetention path pruned them);
//   - monitor_enqueue_outbox: 7 days, settled rows only (pending and
//     dispatching rows are live work);
//   - replay_bundles: 30 days (replay evidence, same window as job history);
//   - semantic_cache_entries: 30 days, keyed on stored_at (the observation
//     time, not the write time) — the cache plane is a rebuildable store, so
//     an expired entry is a miss, never a lost fact.
//
// Tables that are empty on this deployment and stay empty under this plan are
// documented in docs/tickets/audit-lean-20261207/archive/10-retention-ttl-database.md:
// they all have live writers, so no migration drops them.
//
// api_requests keeps its existing DeleteOldAPIRequests path in
// maintenance.RunCleanup so the historical result key does not change.
func DefaultRetentionOps(now time.Time) []RetentionOp {
	now = now.UTC()
	telemetry := now.AddDate(0, 0, -7)
	history := now.AddDate(0, 0, -30)
	deadLetter := now.AddDate(0, 0, -14)
	outbox := now.AddDate(0, 0, -7)
	evicted := now.AddDate(0, 0, -7) // registry events + progress/deferral events
	steps := now.AddDate(0, 0, -14)
	runObs := now.AddDate(0, 0, -5)
	snapshots := now.AddDate(0, 0, -3)

	return []RetentionOp{
		{Table: "job_registry_metrics", TimeColumn: "created_at", Cutoff: telemetry},
		{Table: "job_registry_events", TimeColumn: "created_at", Cutoff: evicted},
		{Table: "job_payloads", TimeColumn: "created_at", Cutoff: history, TerminalJobOnly: true},
		{Table: "dead_letter_jobs", TimeColumn: "failed_at", Cutoff: deadLetter},
		{
			Table:      "outbox_events",
			TimeColumn: "completed_at",
			Cutoff:     outbox,
			Predicate:  `"status" = 'completed' AND "completed_at" IS NOT NULL`,
		},
		{Table: "job_events", TimeColumn: "created_at", Cutoff: evicted, Predicate: `"type" IN ('progress', 'job_deferred')`},
		{Table: "job_steps", TimeColumn: "created_at", Cutoff: steps},
		{
			Table:            "job_results",
			TimeColumn:       "created_at",
			Cutoff:           steps,
			TerminalJobOnly:  true,
			KeepLatestPerJob: true,
		},
		{Table: "run_observability", TimeColumn: "created_at", Cutoff: runObs},
		{Table: "run_report_snapshots", TimeColumn: "captured_at", Cutoff: snapshots},
		{Table: "resource_observations", TimeColumn: "observed_at", Cutoff: telemetry},
		{Table: "render_attempt_analytics", TimeColumn: "recorded_at", Cutoff: telemetry},
		{Table: "run_resource_samples", TimeColumn: "observed_at", Cutoff: telemetry},
		{Table: "run_resource_aggregates", TimeColumn: "updated_at", Cutoff: telemetry},
		{Table: "run_resource_reports", TimeColumn: "created_at", Cutoff: telemetry},
		{
			Table:      "monitor_enqueue_outbox",
			TimeColumn: "created_at",
			Cutoff:     telemetry,
			Predicate:  `"state" NOT IN ('pending', 'dispatching')`,
		},
		{Table: "replay_bundles", TimeColumn: "created_at", Cutoff: history},
		// The cache plane is rebuildable derived state: pruning an entry costs
		// one recomputation, so it follows the same 30-day window as history.
		{Table: "semantic_cache_entries", TimeColumn: "stored_at", Cutoff: history},
	}
}
