<!-- GENERATED FILE — DO NOT EDIT. Run `go run ./cmd/velox-knobs -write` after editing internal/app/knobs/registry.go. -->

# VELOX_* knobs — registry

Single source: `internal/app/knobs/registry.go`. The composition root reads
these names through that package, logs every non-default value at boot, and
a test fails when a `VELOX_*` name appears in `internal/app/wiring` without
a registry entry.

| Knob | Kind | Default | Owner | Safe in production | Description |
| --- | --- | --- | --- | --- | --- |
| `VELOX_ALLOW_NO_FINAL_JOB` | env |  | `internal/app/wiring/wire_script.go` | unset (boot fails closed without the final-job handoff in --mode all\|worker) | Explicit opt-out that lets a job-running mode boot without the remote final-job handoff; final_job=true requests then fail closed at submit. |
| `VELOX_ARTIFACT_TOKEN` | env |  | `internal/app/modules/script/remote_final_job.go` | unset (or artifact-store token) | Bearer token used by remote_final_job when downloading artifacts from the artifact store. |
| `VELOX_ASSET_PREWARM` | env | on | `internal/app/modules/script/remote_final_job_prewarm.go` | on | Sends the best-effort cache-only t=0 asset prewarm to the pinned worker after MEDIA_PREFLIGHT (off disables speculative downloads). |
| `VELOX_ASSET_PREWARM_MAX_BYTES` | config | 2147483648 | `internal/app/modules/script/remote_final_job_prewarm.go` | 2147483648 | Byte budget for speculative stock-pool prewarm; mandatory intro/outro and explicit stock bindings are always offered. |
| `VELOX_CONCURRENT_OLLAMA_CALLS` | config | 4 | `internal/platform/config/types.go` | 4 | Parallel Ollama calls allowed per host. |
| `VELOX_CONCURRENT_VIDEO_EXTRACTS` | config | 5 | `internal/platform/config/types.go` | 5 | Parallel stock-video extraction jobs. |
| `VELOX_MEDIA_CPU_BUDGET_PERCENT` | config | 80 | `internal/platform/media/budget.go` | 80 | Share of hardware threads all media encoders/cutters may use together; capacity = floor(cores*pct/100)/encoder_threads. |
| `VELOX_MEDIA_BUDGET_MODE` | config | shared | `internal/platform/media/budget.go` | shared | shared = one host-wide media admission budget; legacy = pre-2026-12-26 per-launcher bounds. |
| `VELOX_CREDENTIALS_FILE` | config | credentials.json | `internal/platform/config/types_misc.go` | /etc/pipelinegen/credentials.json | OAuth client credentials file used by the Drive publisher. |
| `VELOX_DRIVE_STRICT_STARTUP_VALIDATION` | config | true | `internal/app/wiring/build_bundles_drive_gates.go` | true | Fail boot when Drive credentials/roots are invalid; false is the soft-mode escape hatch. |
| `VELOX_EDITORIAL_BACKGROUNDS_DIR` | env |  | `internal/app/modules/media/editorial_assets_bootstrap.go` | unset (plates are fetched and verified from Drive) | Local directory of certified editorial plate fixtures; an optimization, not the authority. |
| `VELOX_FAKE_FINAL_JOB` | env |  | `internal/app/modules/script/fake_final_job.go` | unset | Simulate the remote final-job handoff so a run measures only the local pipeline. |
| `VELOX_FINAL_AUDIO_CACHE_DIR` | env |  | `internal/app/modules/script_generation_bindings.go` | unset (default cache root) | Relocates the per-run final-audio cache. |
| `VELOX_FINAL_JOB_ATTACH_SECONDS` | env | 0 | `internal/app/modules/script/remote_final_job_config.go` | 0 | Maximum seconds for the first bounded wait on a remote render (0 waits for the remote client poll deadline). |
| `VELOX_FINAL_JOB_COPY_CERTIFIED_WINDOWS` | env | 1 | `internal/app/wiring/final_job_segment_prepare.go` | 1 (enabled) | Packet-copies certified aligned windows instead of re-encoding them; set 0 only for A/B measurement. |
| `VELOX_FINAL_JOB_CREDENTIALS_FILE` | env |  | `internal/app/modules/script/remote_final_job_config.go` | /etc/pipelinegen/final_job_credentials.json | Credentials file carrying the final-job bearer token when VELOX_FINAL_JOB_M2M_SECRET is unset. |
| `VELOX_FINAL_JOB_DRIVE_DESTINATION_ID` | env |  | `internal/app/modules/script/remote_final_job_config.go` | unset until the Master Drive destination is configured | Master-side Google Drive destination folder ID for remote final-job delivery; contains no token or OAuth credential. |
| `VELOX_FINAL_JOB_DUMP_DIR` | env |  | `internal/app/modules/script/remote_final_job.go` | unset | Optional directory that keeps the exact final-job prepare/finalize envelopes for diagnosis (off by default; may contain payload text). |
| `VELOX_FINAL_JOB_FRAGMENT_CACHE_DIR` | env |  | `internal/app/wiring/final_job_fragment_io.go` | unset (dataDir/final-job-fragments) | Relocates or disables the final-job fragment cache; off/disabled/none disables it. |
| `VELOX_FINAL_JOB_M2M_SECRET` | env |  | `internal/app/modules/script/remote_final_job_config.go` | 64-hex secret from the host env file | Per-client bearer secret for job.submit against the Master. |
| `VELOX_FINAL_JOB_MASTER_URL` | env |  | `internal/app/modules/script/remote_final_job_config.go` | https://<master-host> | Master URL for the remote final-job handoff; unset falls back to the configured base URL. |
| `VELOX_FINAL_JOB_PREPARE_LANES` | env | 4 | `internal/app/wiring/final_job_segment_prepare.go` | 4 (1..16) | Number of final-job fragments prepared in parallel; 0 or malformed fails the job. |
| `VELOX_FINAL_JOB_QUEUE_SECONDS` | env | 180 | `internal/app/modules/script/remote_final_job_config.go` | 180 | How long a handoff may sit NOT-STARTED before it is handed back (0 disables the budget). |
| `VELOX_FINAL_JOB_SOCIAL_CATALOG` | env |  | `internal/app/modules/script/remote_final_job_catalog.go` | master | Catalog a final job resolves publishing_targets channel names with: master (the Master's unified catalog, default) or instaedit (legacy view the Master's delivery planner does not own). |
| `VELOX_FINAL_JOB_SPLIT_PREPARE` | env | on | `internal/app/modules/script/remote_final_job_split.go` | on (the adapter checks overlay_projection_finalize and falls back to serial) | Enables the split base PREPARE that overlaps the final overlay render; defaults on and falls back to serial when the Master lacks overlay_projection_finalize. |
| `VELOX_FINAL_JOB_WORKER_ID` | env |  | `internal/app/modules/script/remote_final_job_config.go` | unset (Master places the job) | Pins the handoff to one worker; the retired worker-51 id is rejected loudly. |
| `VELOX_MASTER_ADMIN_TOKEN` | env |  | `internal/app/modules/script/remote_final_job.go` | unset (or Master admin token) | Fallback bearer token used by remote_final_job when VELOX_ARTIFACT_TOKEN is unset. |
| `VELOX_MEDIA_MANIFEST_PATH` | env |  | `internal/capabilities/scripts/adapters/media_manifest_shim.go` | unset | Opt-in media_manifest fast-path used by the composition root. |
| `VELOX_MEDIA_OUTBOX_CONCURRENCY` | config | 4 | `internal/platform/config/types.go` | 4 | Aggregate-ordered lanes draining one claimed media outbox batch; 1 restores the serial drain. |
| `VELOX_POLL_MAX_BACKOFF` | config | 60s | `internal/platform/config/jobs.go` | 60s | Ceiling of the job-runner poll backoff. |
| `VELOX_PROGRESS_COALESCE_WINDOW` | config | 100ms | `internal/platform/config/jobs.go` | 100ms | Window over which job progress writes are coalesced (0 = passthrough). |
| `VELOX_RUST_MEDIASAMPLER_PATH` | env | bin/mediasampler | `internal/app/modules/media_pool_ranker.go` | bin/mediasampler | Rust mediasampler worker used by the canonical media ranker (rank_candidates). |
| `VELOX_SCENE_GENERATION_TIMEOUT` | env | 90s (gemma e2b/e4b) / 3m | `internal/app/modules/script/scene_text_generator.go` | unset (small-model 90s ceiling, 3m otherwise) | Wall-clock budget for ONE scene text generation attempt; overrides the small-local-model ceiling and the generic 3m window. |
| `VELOX_SCHEDULER_INTERVAL` | config | 30s | `internal/platform/config/jobs.go` | 30s | Scheduler tick interval for background jobs. |
| `VELOX_SCRIPT_OVERLAP_MAX` | env | 0.35 | `internal/capabilities/script/preflight_script_overlap.go` | 0.35 (35% of 8-word shingles) | Maximum share of an episode's 8-word shingles that may also appear in one delivered episode of the same project/language before SCRIPT_DUPLICATE_OVERLAP refuses the preflight. |
| `VELOX_SCRIPT_TOTAL_TIMEOUT` | env | 45m | `internal/app/modules/script/scene_text_generator.go` | 45m (values below 1m are ignored) | Wall-clock cap for ONE item's whole scene-text phase; every per-scene deadline derives from it, so retries and several long segments cannot keep a run alive past it (ticket 07). |
| `VELOX_SCRIPTS_LOCALIZED_RENDER_GLOBAL_CONCURRENCY` | config | 6 | `internal/platform/config/scripts.go` | 6 (machine render ceiling) | Machine-wide ceiling for localized render jobs. |
| `VELOX_SCRIPTS_TTS_CONCURRENCY` | config | 0 | `internal/platform/config/scripts.go` | 0 (defer to the voiceover provider bound, then 4) | Concurrency of the script-generation voiceover pool; 0 defers to the voiceover provider bound and then to 4. |
| `VELOX_SERVER_LOCK_PATH` | env | <data_dir>/pipelinegen.lock | `cmd/server/main.go` | unset (per-data-dir default) | Exclusive process lock that refuses a second PipelineGen instance on the same data directory, naming the holder PID. |
| `VELOX_YOUTUBE_ASYNC_ENRICHMENT` | env |  | `internal/capabilities/youtube/usecase/process_segment_step6to9.go` | unset (inline enrichment) until the outbox worker is certified | Commit YouTube clips before asynchronous metadata enrichment; boot refuses when the media outbox worker is unavailable. |

## Inventory-only names

These look like knobs but are not deployment configuration; they are kept in
the table so the inventory is complete.

| Name | Kind | Owner | What it is |
| --- | --- | --- | --- |
| `VELOX_ASSEMBLY_READY_V1` | marker | `internal/kernel/media/assembly_contract.go` | Assembly contract identifier (one audio stream, closed GOP), printed by media handoff logs; never read as configuration. |
| `VELOX_ENQUEUE` | marker | `internal/capabilities/scripts/performance/resolver.go` | Execution step name used by the render-enqueue performance phase; never read as configuration. |
| `VELOX_FEATURE_CLIP_INDEXER_ENABLED` | marker | `internal/app/wiring/build_process_bundle.go` | Historical escape-hatch name for the embedding sidecar; the effective toggle is config clip_indexer.enabled (read in buildIndexDeps). |
| `VELOX_OVERLAY_VIDEO_ONLY_V1` | marker | `internal/kernel/media/assembly_contract.go` | Legacy overlay video-only assembly contract identifier; never read as configuration. |
| `VELOX_RUST_SEMANTIC_ENGINE_PATH` | test-only | `internal/app/wiring/semantic_blend_live_test.go` | Rust semantic-engine binary used by the opt-in live blend test. |
| `VELOX_SEMANTIC_BLEND_FIXTURE` | test-only | `internal/app/wiring/semantic_blend_live_test.go` | Fixture payload for the opt-in live semantic blend test. |
| `VELOX_SEMANTIC_BLEND_LIVE` | test-only | `internal/app/wiring/semantic_blend_live_test.go` | Enables the opt-in live semantic provider blend test. |
