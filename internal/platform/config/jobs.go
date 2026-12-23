package config

import (
	"fmt"
	"strings"
)

// Clip render delivery modes (CR-19).
const (
	// ClipRenderDeliveryDrive is the historical behaviour: the certified
	// artifact is committed with a durable Drive-delivery outbox intent.
	ClipRenderDeliveryDrive = "drive"
	// ClipRenderDeliveryObjectStore commits the RenderingGen object-store
	// locator as the PRIMARY location and emits no Drive intent. The bytes are
	// served by GET /api/v1/media/assets/:id/content.
	ClipRenderDeliveryObjectStore = "object_store"
	// ClipRenderDeliveryBoth keeps the Drive outbox intent and also commits
	// the object-store locator (transition/migration mode).
	ClipRenderDeliveryBoth = "both"
)

// NormalizeClipRenderDeliveryMode validates the operator-selected delivery
// mode. An empty value is `object_store` (the canonical mode: bytes are served
// by the authenticated media route and Drive is delivery-only), anything else
// is a fail-closed configuration error.
func NormalizeClipRenderDeliveryMode(raw string) (string, error) {
	switch mode := strings.ToLower(strings.TrimSpace(raw)); mode {
	case "":
		return ClipRenderDeliveryObjectStore, nil
	case ClipRenderDeliveryDrive, ClipRenderDeliveryObjectStore, ClipRenderDeliveryBoth:
		return mode, nil
	default:
		return "", fmt.Errorf("invalid clip render delivery mode %q (want drive, object_store or both)", raw)
	}
}

// YouTube clip Drive delivery modes (Dec 2026).
const (
	// YouTubeClipDeliverySync is the historical behaviour: the extraction
	// segment uploads the clip video + transcript sidecar to Drive BEFORE the
	// clip row is committed, and a Drive failure fails the segment with a
	// typed retryable error. The job therefore reports success only when the
	// bytes are already on Drive.
	YouTubeClipDeliverySync = "sync"
	// YouTubeClipDeliveryDeferred commits the clip row together with a durable
	// delivery intent (same PostgreSQL transaction) and lets the media outbox
	// worker perform the upload. It removes two Drive create+upload+verify
	// round-trips from the per-clip critical path; the row's drive_file_id
	// arrives shortly after the job reports success and the clip exposes
	// delivery_status="pending" until then.
	YouTubeClipDeliveryDeferred = "deferred"
)

// NormalizeYouTubeClipDeliveryMode validates the operator-selected YouTube
// clip delivery mode. An empty value is `sync` (the historical, safest
// default), anything else is a fail-closed configuration error — a typo must
// not silently move every clip to deferred delivery.
func NormalizeYouTubeClipDeliveryMode(raw string) (string, error) {
	switch mode := strings.ToLower(strings.TrimSpace(raw)); mode {
	case "":
		return YouTubeClipDeliverySync, nil
	case YouTubeClipDeliverySync, YouTubeClipDeliveryDeferred:
		return mode, nil
	default:
		return "", fmt.Errorf("invalid youtube clip delivery mode %q (want sync or deferred)", raw)
	}
}

// JobsConfig holds job-related configuration.
type JobsConfig struct {
	LeaseTTLSeconds       int `yaml:"lease_ttl_seconds" default:"300"`
	MaxParallelPerProject int `yaml:"max_parallel_per_project" default:"16"`
	// ClipRenderSettleWorkers is the DEDICATED budget for clip.render
	// render_phase=settle continuations. A settle phase owns a worker slot for
	// the whole remote RenderingGen render, so on the shared pool N clips in
	// flight pin N general-purpose slots doing nothing but waiting. This pool
	// claims ONLY clip.render settle jobs, and the general pool EXCLUDES them
	// (see kernel/job.PayloadNotMatch), so a slow GPU backlog can no longer
	// starve script/voiceover/upload jobs. 0 disables the split (everything
	// returns to one unscoped pool, the pre-guardrail behaviour).
	ClipRenderSettleWorkers int `yaml:"clip_render_settle_workers" env:"VELOX_CLIP_RENDER_SETTLE_WORKERS" default:"16"`
	// ClipRenderSettleWaitSeconds is how long ONE clip.render settle attempt
	// holds its lane on a running remote render before handing the attempt
	// back. The settle child is deferred (job.OutcomeDeferred — a WAIT that
	// spends no retry budget) and re-dispatched, so the lane pool tracks the
	// renders that are actually READY, not every render that is in flight.
	// 180s is the measured policy, not a preference: on 2026-12-10 the 48h
	// telemetry showed 550 clip.render deferral attempts and a clip.render
	// stage averaging ~75s, already ABOVE the old 60s budget, so the common
	// clip paid at least one deferral plus its re-queue wait. The
	// settle pool is dedicated (16 lanes by default), so a longer bounded wait
	// does not steal general worker slots. 0 disables the deferral entirely.
	ClipRenderSettleWaitSeconds int `yaml:"clip_render_settle_wait_seconds" env:"VELOX_CLIP_RENDER_SETTLE_WAIT_SECONDS" default:"180"`
	// ClipRenderSettleWindowSeconds bounds how long a settle continuation may
	// keep re-polling before it stops deferring and waits the render out in a
	// SINGLE attempt. It is the loop guard: without it, a render that never
	// reports terminal would be re-dispatched forever. 0 disables the
	// deferral entirely (same effect as the wait knob).
	ClipRenderSettleWindowSeconds int `yaml:"clip_render_settle_window_seconds" env:"VELOX_CLIP_RENDER_SETTLE_WINDOW_SECONDS" default:"1200"`
	// ClipRenderDeliveryMode selects how a rendered clip is delivered:
	// `object_store` (default: no Drive upload; the certified locator is the
	// primary location and bytes are served by the authenticated media route),
	// `drive` (legacy explicit override) or `both` (transitional). The old
	// `drive` default silently uploaded every standalone clip.render run to
	// Google Drive. See CR-19.
	ClipRenderDeliveryMode string `yaml:"clip_render_delivery_mode" env:"VELOX_CLIP_RENDER_DELIVERY_MODE" default:"object_store"`
	// YouTubeClipDeliveryMode selects whether an extracted YouTube clip is
	// uploaded to Drive INSIDE the extraction job (`sync`, historical) or
	// committed with a durable outbox intent and delivered afterwards
	// (`deferred`). Deferred removes the Drive round-trips from the per-clip
	// critical path; see NormalizeYouTubeClipDeliveryMode.
	YouTubeClipDeliveryMode string `yaml:"youtube_clip_delivery_mode" env:"VELOX_YOUTUBE_CLIP_DELIVERY_MODE" default:"sync"`
	// YoutubeCutCopyFirst gates the copy-first YouTube cut decision (ticket
	// #139). True (default) lets the canonical CutModeResolver stream-copy a
	// segment whose staged source is already canonical and keyframe-aligned;
	// false forces the certified x264 render for every segment, the documented
	// rollback lever without a rebuild.
	YoutubeCutCopyFirst   bool   `yaml:"youtube_cut_copy_first" env:"VELOX_YOUTUBE_CUT_COPY_FIRST" default:"true"`
	AutoCleanupHours      int    `yaml:"auto_cleanup_hours" default:"24"`
	CatalogSyncInterval   string `yaml:"catalog_sync_interval" env:"VELOX_CATALOG_SYNC_INTERVAL" default:"6h"`
	YouTubeExtractTimeout int    `yaml:"youtube_extract_timeout_seconds" env:"VELOX_YOUTUBE_EXTRACT_TIMEOUT" default:"1200"`
	// YoutubeMaxSegmentDurationSeconds caps the per-clip duration the
	// YouTube segment pipeline accepts (SegmentPolicy.MaxDuration). The
	// canonical default is 60s (DefaultSegmentPolicy); production may
	// raise it (e.g. 120 for 2-minute clips) via config/env without
	// touching the shared default policy.
	YoutubeMaxSegmentDurationSeconds int `yaml:"youtube_max_segment_duration_seconds" env:"VELOX_YOUTUBE_MAX_SEGMENT_DURATION_SECONDS" default:"60"`
	// YoutubeSectionDownloadTimeoutSeconds bounds ONE time-range download
	// (the download-sections fetch that produces a single clip window, and the
	// equivalent staged-section fetch). The historical value was a hardcoded
	// 10 minutes, which fits a <=60s window comfortably but not a 10-minute
	// one: the section is ~10x the bytes and YouTube throttles long ranges, so
	// the process is killed mid-download and the segment fails as terminal.
	// Operators raising YoutubeMaxSegmentDurationSeconds must raise this in
	// step; the default preserves the historical 600s bound.
	YoutubeSectionDownloadTimeoutSeconds int    `yaml:"youtube_section_download_timeout_seconds" env:"VELOX_YOUTUBE_SECTION_DOWNLOAD_TIMEOUT_SECONDS" default:"600"`
	MaintenanceInterval                  string `yaml:"maintenance_interval" default:"24h"`
	BackupInterval                       string `yaml:"backup_interval" default:"6h"`
	IndexingInterval                     string `yaml:"indexing_interval" default:"15m"`
	RetentionDays                        int    `yaml:"retention_days" env:"VELOX_RETENTION_DAYS" default:"30"`
	// RetentionInterval is the periodic sweeper tick interval — controls how
	// often the job_events retention sweeper runs (when RetentionDays > 0).
	// Default 12h: balances bounded DELETE-load (lock contention) against
	// operator visibility (operator dashboards refresh 4×/day at this rate,
	// matching the pgvector-stale-cleaner cadence in pre-Wave 22 docs).
	// Accepts a duration string ("30m", "12h", "1h"); empty falls back to 12h.
	RetentionInterval string `yaml:"retention_interval" env:"VELOX_RETENTION_INTERVAL" default:"12h"`
	// Disk admission gate (#136): shared mount-capacity reservation for heavy
	// jobs. Stop threshold and hysteresis are percentages; the reserve is
	// headroom kept free in addition to the per-job estimate.
	DiskAdmissionEnabled           bool `yaml:"disk_admission_enabled" env:"VELOX_DISK_ADMISSION_ENABLED" default:"true"`
	DiskAdmissionWarningPercent    int  `yaml:"disk_admission_warning_percent" env:"VELOX_DISK_ADMISSION_WARNING_PERCENT" default:"80"`
	DiskAdmissionStopPercent       int  `yaml:"disk_admission_stop_percent" env:"VELOX_DISK_ADMISSION_STOP_PERCENT" default:"90"`
	DiskAdmissionHysteresisPercent int  `yaml:"disk_admission_hysteresis_percent" env:"VELOX_DISK_ADMISSION_HYSTERESIS_PERCENT" default:"5"`
	DiskAdmissionReserveMB         int  `yaml:"disk_admission_reserve_mb" env:"VELOX_DISK_ADMISSION_RESERVE_MB" default:"512"`
	DiskAdmissionTTLSeconds        int  `yaml:"disk_admission_ttl_seconds" env:"VELOX_DISK_ADMISSION_TTL_SECONDS" default:"1800"`
	DiskAdmissionEstimateMB        int  `yaml:"disk_admission_estimate_mb" env:"VELOX_DISK_ADMISSION_ESTIMATE_MB" default:"1024"`
	// PR-Polling / ADR-0002 §D6.5 (June 2026): exponential-backoff
	// knobs for the server-side Worker poll loop. Three new fields
	// (all forwarded into Worker.BackoffConfig at composition time):
	//   - PollMaxBackoff is the cap on the per-poll sleep duration
	//     (exponential: pollEvery → 2× → 4× → … → PollMaxBackoff). The
	//     default 60s matches the pgvector-stale-cleaner historical
	//     cadence and bounds the worst-case Enqueue→Claim latency
	//     under sustained idle.
	//   - PollJitterFraction is the AWS-style full-jitter factor
	//     (https://aws.amazon.com/blogs/architecture/exponential-backoff-and-jitter/).
	//     actual_sleep = rand(0, current_backoff) per Worker per
	//     iteration; spreads thundering-herd wake-ups across the
	//     pool. 0.0 = deterministic burn of full backoff; 1.0 =
	//     uniform [0, current_backoff]. Default 0.5.
	//   - PollConsecutiveEmptyBeforeBackoff is the threshold of
	//     CONSECUTIVE empty Claims before the backoff curve
	//     escalates. Below threshold: stay at BaseInterval (=
	//     PollEvery). Above: doubles every subsequent empty claim,
	//     capped at PollMaxBackoff. Default 3; 0 disables escalation
	//     entirely (legacy fixed-poll behaviour — emergency unblock).
	// Operators alert on:
	//   rate(worker_backoff_events_total[5m]) > 0
	// for sustained periods (idle Workers accumulating backoff = the
	// queue is empty AND jobs are not being enqueued; useful BUT -
	// normally operators see this on a steady-state worker pool).
	PollMaxBackoff                    string  `yaml:"poll_max_backoff" env:"VELOX_POLL_MAX_BACKOFF" default:"60s"`
	PollJitterFraction                float64 `yaml:"poll_jitter_fraction" env:"VELOX_POLL_JITTER_FRACTION" default:"0.5"`
	PollConsecutiveEmptyBeforeBackoff int     `yaml:"poll_consecutive_empty_before_backoff" env:"VELOX_POLL_CONSECUTIVE_EMPTY_BEFORE_BACKOFF" default:"3"`

	// ProgressCoalesceWindow gates the per-jobID in-memory coalescing
	// of broker.Progress(...) calls (PR-Progress / ADR-0002 §D6.4, June 2026).
	// A worker that emits Progress(pct, msg) at >10Hz for one jobID is
	// banner-spam today: each call writes an UPDATE jobs + a separate
	// AddEvent INSERT into job_events. The coalescer buffers the latest
	// (pct, msg) per jobID and flushes 1 UPDATE + 1 INSERT per window.
	// Accepts a duration string ("100ms", "250ms", "500ms", "5s");
	// empty falls back to 100ms. 0 disables coalescing (passthrough;
	// documented as the emergency-unblock escape hatch — every
	// call writes its own row). Operators alert on
	// `rate(job_progress_events_total) / rate(job_progress_calls_total)`
	// dropping below 1.0 once coalescing is enabled: a ratio strictly
	// below 1.0 is the canonical "coalescer is reducing event pressure"
	// signal (the ratio equals calls = exact-passthrough, ratio !=
	// 0 means at least some coalescing happened, ratio = 0 means
	// every call was coalesced away by a faster-emitting same-bucket).
	// The ratio also catches misconfig: a window of 0 should report
	// ratio = 1.0 — if it doesn't the metric wiring is broken.
	ProgressCoalesceWindow string `yaml:"progress_coalesce_window" env:"VELOX_PROGRESS_COALESCE_WINDOW" default:"100ms"`
	// SearchRateLimit limits YouTube search API calls per hour for search_queries.
	// 0 = unlimited. Default 10/hour is safe for YouTube free tier (100 units/day).
	SearchRateLimit int `yaml:"search_rate_limit" default:"10"`

	// PR-Queue-Split / ADR-0003: the jobs plane is now the canonical
	// execution store. The split is enabled by default after the benchmark
	// gate was exceeded; the flag remains as an explicit rollback switch for
	// staged deployments and migrations.
	//
	// SplitDBEnabled — when true (and cfg boot wiring succeeds), the
	// composition root opens jobs.db.sqlite alongside media.db.sqlite,
	// runs migrations/sqlite_jobs/*.sql on it, and routes *SQLiteStore
	// reads/writes to the new jobs DB instead of media.db.sqlite. Default
	// OFF to keep today's production deployments unaffected.
	//
	// JobsDBPath — filesystem path for jobs.db.sqlite. When empty (default),
	// the composition root derives the canonical path at
	// <DataDir>/jobs/jobs.db.sqlite. Operators can override for alternate
	// layouts (for example a dedicated local volume for queue I/O).
	// The override is a string substitution, not a remap; operators
	// who need the jobs DB on a different volume set the path explicitly.
	SplitDBEnabled bool   `yaml:"split_db_enabled" env:"VELOX_SPLIT_DB_ENABLED" default:"true"`
	JobsDBPath     string `yaml:"jobs_db_path" env:"VELOX_JOBS_DB_PATH" default:""`

	// ── Deferred job scheduling (scheduler capability) ────────────────
	//
	// A job enqueued with a future scheduled_at is persisted as SCHEDULED and
	// promoted to QUEUED by the job scheduler. These three knobs bound that
	// promotion:
	//
	//   - SchedulerDailyQuota caps promotions per UTC day (0 = unlimited).
	//     Default 5000 matches the "5000 jobs/day" operational target; the
	//     5001st due job stays SCHEDULED and rolls into the next day.
	//   - SchedulerMaxConcurrent caps how many jobs may be in flight
	//     (LEASED/RUNNING/FINALIZING) when a scheduled job is admitted
	//     (0 = unlimited). The worker pool budget already bounds real
	//     parallelism; this is the scheduling-side headroom guard.
	//   - SchedulerInterval is the base cadence of the promotion loop; when no
	//     work is due the loop sleeps until the next scheduled run_at.
	SchedulerDailyQuota    int    `yaml:"scheduler_daily_quota" env:"VELOX_SCHEDULER_DAILY_QUOTA" default:"5000"`
	SchedulerMaxConcurrent int    `yaml:"scheduler_max_concurrent" env:"VELOX_SCHEDULER_MAX_CONCURRENT" default:"0"`
	SchedulerInterval      string `yaml:"scheduler_interval" env:"VELOX_SCHEDULER_INTERVAL" default:"30s"`

	// ScriptLongformMaxConcurrent bounds how many HEAVY script.generate jobs
	// may run at once (ticket 16, P1-6). Three 90-scene jobs at the same time
	// tripled every phase and expired a lease. Default 1; 0 disables the lane.
	ScriptLongformMaxConcurrent int `yaml:"script_longform_max_concurrent" env:"VELOX_SCRIPT_LONGFORM_MAX_CONCURRENT" default:"1"`
	// ScriptLongformMinScenes is the scene count above which a job is heavy.
	ScriptLongformMinScenes int `yaml:"script_longform_min_scenes" env:"VELOX_SCRIPT_LONGFORM_MIN_SCENES" default:"20"`
	// ScriptLongformRetrySeconds is the fallback re-dispatch cadence while the
	// lane is busy. LongformLane.SetOnRelease wakes a parked job immediately
	// when a slot is released, so this only bounds the pathological case where
	// the wake-up callback is missed (e.g. process restart). 60s avoids the 5s
	// deferral storm measured on 2026-12-16 (17.496 deferrals/day).
	ScriptLongformRetrySeconds int `yaml:"script_longform_retry_seconds" env:"VELOX_SCRIPT_LONGFORM_RETRY_SECONDS" default:"60"`

	// ScriptVerbatimMaxConcurrent bounds concurrent heavy VERBATIM jobs
	// (source_text_verbatim=true: no text model, no Ollama/GPU-text call).
	// They run in their own lane so they never queue behind a generative
	// longform job while still bounding TTS + render fan-out. 0 disables it.
	ScriptVerbatimMaxConcurrent int `yaml:"script_verbatim_max_concurrent" env:"VELOX_SCRIPT_VERBATIM_MAX_CONCURRENT" default:"4"`

	// EnableBackgroundJobs controls whether background workers/schedulers run.
	// Default true; set to false via env VELOX_ENABLE_BACKGROUND_JOBS=false for dev mode.
	EnableBackgroundJobs bool `yaml:"enable_background_jobs" env:"VELOX_ENABLE_BACKGROUND_JOBS" default:"true"`
	// EnableChannelMonitor controls the YouTube channel monitor scheduler.
	// Default false; opt-in via env VELOX_ENABLE_CHANNEL_MONITOR=true.
	EnableChannelMonitor bool `yaml:"enable_channel_monitor" env:"VELOX_ENABLE_CHANNEL_MONITOR" default:"false"`
	// PR-Deletion-Reconciler / Blocco 3.2 (June 2026): two knobs
	// gate the DeletionReconciler ticker.
	//
	// DeletionReconcilerInterval is the periodic tick that scans
	// media_assets for deletion-stuck rows + re-emits the appropriate
	// outbox event. Default 15min balances operator visibility against
	// per-tick DB scan load (the query is bounded by batchSize=100,
	// see internal/platform/sqlite/deletion/stuck_row_scanner.go).
	//
	// DeletionReconcilerStuckThreshold is the age cutoff: rows whose
	// updated_at is older than now-threshold are eligible for
	// re-emission. Default 30min matches the Blocco 5 outbox-pool
	// backoff cap (90s × ~20 retries = 30min) — a row stuck beyond
	// this is a worker-crash or infra-fault that the pool cannot
	// self-recover from, not a transient retry storm.
	//
	// Operators alert on:
	//   rate(deletion_reconciler_actions_total[5m]) > 0  (reconciler
	//   is dispatching; expected only on recovery from bumps/crashes)
	//   AND
	//   rate(deletion_reconciler_actions_total[1h]) == 0
	// (reconciler is healthy when no actions are emitted; sustained
	// non-zero rate indicates a recurring bug).
	DeletionReconcilerInterval       string `yaml:"deletion_reconciler_interval" env:"VELOX_DELETION_RECONCILER_INTERVAL" default:"15m"`
	DeletionReconcilerStuckThreshold string `yaml:"deletion_reconciler_stuck_threshold" env:"VELOX_DELETION_RECONCILER_STUCK_THRESHOLD" default:"30m"`
	// NOTE (POSTGRES-MEDIA-CUTOVER): projection_reconciler_interval was the tick
	// of the SQLite→legacy media projection-reconciler, removed with the media
	// cutover. The key is intentionally NOT declared any more: a leftover value
	// in an operator config.yaml is ignored (media parity is transactional in
	// PostgreSQL + pgvector), and re-declaring it would advertise a ticker that
	// no longer exists.
	// Entity image catalog recertification validates stale and retryable broken
	// remote URLs without touching materialized Drive assets.
	EntityImageRecertificationInterval  string `yaml:"entity_image_recertification_interval" env:"VELOX_ENTITY_IMAGE_RECERTIFICATION_INTERVAL" default:"24h"`
	EntityImageRecertificationBatchSize int    `yaml:"entity_image_recertification_batch_size" env:"VELOX_ENTITY_IMAGE_RECERTIFICATION_BATCH_SIZE" default:"100"`
}
