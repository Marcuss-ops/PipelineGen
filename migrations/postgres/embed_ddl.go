// Package migration re-exports the production PostgreSQL media-domain
// migration DDL as compile-time-embedded strings so integration tests can
// apply the canonical schema at runtime without shipping a hand-copied
// string constant.
//
// The package name is `migration` — mirroring the SQLite sibling bridge at
// migrations/sqlite/embed_ddl.go — so both schema families share one
// discoverable convention.
//
// SSOT (godlike/06): the bytes embedded here are the bytes that the
// canonical PostgreSQL migration runner applies to the media database.
// Drift between this package and the live database becomes a compile-time
// artefact (the test binary carries stale DDL until the .sql file changes),
// not a silent failure mode.
//
// Fail-closed (godlike/07): every embedded statement uses IF NOT EXISTS /
// OR REPLACE — re-applying on a populated database is a no-op, so
// concurrent application in test setup is safe.
//
// Test-only by convention: production code MUST NOT depend on this package.
// Production paths apply the migrations through the canonical runner or a
// deployment-managed migration step.
package migration

import _ "embed"

// MediaSchemaDDL is the verbatim CREATE TABLE + index DDL of
// migrations/postgres/001_media_schema.sql — the canonical transactional
// parity core (media_assets, asset_locations, outbox_events,
// media_asset_sources, registry_events, asset_text_tracks) written by
// PostgresMediaCommitter.
//
//go:embed 001_media_schema.sql
var MediaSchemaDDL string

// MediaVectorSurfacesDDL is the verbatim DDL of
// migrations/postgres/002_media_vector_surfaces.sql — the derived media
// surfaces (media_asset_features, media_embedding_families,
// media_embeddings + family validation trigger) written by the enrichment
// pipeline, never by producers.
//
//go:embed 002_media_vector_surfaces.sql
var MediaVectorSurfacesDDL string

// MediaHNSWIndexesDDL is the verbatim DDL of
// migrations/postgres/003_media_hnsw_indexes.sql — the production ANN
// surface: real per-family HNSW indexes over media_embeddings (semantic
// E5 768d + visual SigLIP 1152d) plus the canonical family registrations
// in media_embedding_families. POSTGRES-MEDIA-CUTOVER gates
// SEMANTIC_HNSW_INDEX=TRUE / VISUAL_HNSW_INDEX=TRUE are proven against
// these statements.
//
//go:embed 003_media_hnsw_indexes.sql
var MediaHNSWIndexesDDL string

// MediaTimestampsTimestamptzDDL is the verbatim DDL of
// migrations/postgres/004_media_timestamps_timestamptz.sql — the
// TIMESTAMPTZ expand phase for the media PostgreSQL SSOT (BASELINE_PLAN.md
// §5). It adds *_ts TIMESTAMPTZ mirrors for every hot-path TEXT timestamp,
// backfills from the legacy TEXT siblings, and creates btree/BRIN indexes
// on the new typed columns. The production dual-write lives in the
// committer (see internal/platform/postgres/media/committer.go).
//
//go:embed 004_media_timestamps_timestamptz.sql
var MediaTimestampsTimestamptzDDL string

// MediaAssetVersionsDDL is the verbatim DDL of
// migrations/postgres/006_media_asset_versions.sql — the sequential
// version history per media asset (asset_versions) written by the
// canonical AssetTxFinalizer.insertAssetVersion. Mirrors SQLite
// migration 105_asset_versions.sql for SSOT parity.
//
//go:embed 006_media_asset_versions.sql
var MediaAssetVersionsDDL string

// MediaClipFoldersDDL is the verbatim DDL of
// migrations/postgres/007_media_clip_folders.sql — the PostgreSQL projection
// required by catalog synchronization before the composition root wires the
// folder repository.
//
//go:embed 007_media_clip_folders.sql
var MediaClipFoldersDDL string

// MediaAssetProcessingDDL is the verbatim DDL of
// migrations/postgres/008_media_asset_processing.sql — the per-step
// pipeline progress surface (asset_processing) written by the canonical
// PostgresMediaCommitter through persistence.AssetProcessingWriter.
// Mirrors SQLite migration 058_asset_processing.sql for SSOT parity; the
// media-authoritative classification means this table belongs to the
// PostgreSQL media database, not the operational mirror.
//
//go:embed 008_media_asset_processing.sql
var MediaAssetProcessingDDL string

// MediaDropAssetFacesDDL is the verbatim DDL of
// migrations/postgres/009_drop_media_asset_faces.sql — the contract
// retirement of the face descriptors (has_faces / face_count /
// largest_face_ratio) from media_asset_features.
//
// It is applied AFTER MediaVectorSurfacesDDL because 002 uses
// CREATE TABLE IF NOT EXISTS: on a database that already carries the
// retired columns, 002 is a no-op and only this DROP converges the shape.
// The face endpoint those columns depended on was never served by any
// service in this deployment, so the columns made the whole features row
// unproducible.
//
//go:embed 009_drop_media_asset_faces.sql
var MediaDropAssetFacesDDL string

// MediaLegacyFileMd5ConvergeDDL is the verbatim DDL of
// migrations/postgres/012_media_legacy_file_md5_converge.sql — the
// idempotent convergence twin of the deployment-managed one-shots 010/011
// (legacy_file_md5 → content_sha256). It must run LAST: every guard probes
// the tables that 001/006 create, and it converges databases where the
// one-shots already ran. Self-bootstrap inclusion is what makes a fresh
// database reach the schema the writer family expects.
//
//go:embed 012_media_legacy_file_md5_converge.sql
var MediaLegacyFileMd5ConvergeDDL string

// MediaThumbURLContractDDL is the verbatim DDL of
// migrations/postgres/013_media_thumb_url_contract.sql — the CONTRACT phase
// of the media_assets thumbnail mirror pair (thumb_url vs thumbnail_url).
// The backfill copies the mirror into the canonical column where it is empty,
// then the mirror column is dropped (guarded, re-runnable). It must run after
// 001_media_schema.sql, which still declares the mirror for historical
// parity.
//
//go:embed 013_media_thumb_url_contract.sql
var MediaThumbURLContractDDL string

// MediaClipRenderCacheDDL is the verbatim DDL of
// migrations/postgres/015_clip_render_cache.sql — the deterministic clip.render
// cache. RA-13 moved the schema out of capabilities/cliprender and into the
// canonical migration ledger; the platform adapter still calls an idempotent
// ensure so a bootstrapped deployment converges without a separate step.
//
//go:embed 015_clip_render_cache.sql
var MediaClipRenderCacheDDL string

// MediaLocalizedRenderReuseDDL is the verbatim DDL of
// migrations/postgres/016_localized_render_reuse.sql — the localized render
// reuse cache. RA-13 moved the schema out of
// capabilities/localization/adapters; the guarded ALTER statements keep the
// migration applicable to deployments that created the table before the Drive
// identity columns existed.
//
//go:embed 016_localized_render_reuse.sql
var MediaLocalizedRenderReuseDDL string

// MediaAutovacuumDDL is the verbatim DDL of 017_media_autovacuum.sql —
// per-table autovacuum thresholds for the high-churn media surfaces.
//
//go:embed 017_media_autovacuum.sql
var MediaAutovacuumDDL string

// MediaDuplicateIndexCleanupDDL is the verbatim DDL of
// 018_duplicate_index_cleanup.sql — guarded drops of redundant media indexes.
//
//go:embed 018_duplicate_index_cleanup.sql
var MediaDuplicateIndexCleanupDDL string

// MediaAutovacuumHotTablesDDL is the verbatim DDL of
// 019_media_autovacuum_hot_tables.sql — the same per-table autovacuum
// thresholds as 017, applied to the remaining high-churn media surfaces the
// live database showed accumulating dead tuples.
//
//go:embed 019_media_autovacuum_hot_tables.sql
var MediaAutovacuumHotTablesDDL string

// MediaLocalizedRenderReuseCopyCertificateDDL is the verbatim DDL of
// 020_localized_render_reuse_copy_certificate.sql — the copy-readiness
// certificate persisted beside a cached localized render, so a warm run can
// reuse the clip without downloading and probing it again.
//
//go:embed 020_localized_render_reuse_copy_certificate.sql
var MediaLocalizedRenderReuseCopyCertificateDDL string

// MediaFolderEdgesDDL is the verbatim DDL of
// migrations/postgres/022_media_folder_edges.sql — the Drive folder
// ID->parent-ID hierarchy used by recursive folder search (ticket 04).
//
//go:embed 022_media_folder_edges.sql
var MediaFolderEdgesDDL string

// MediaRegistryEventsRetentionDDL is the verbatim DDL of
// 023_media_registry_events_retention.sql — time index for registry_events
// retention (audit 2026-12-23, ticket 05).
//
//go:embed 023_media_registry_events_retention.sql
var MediaRegistryEventsRetentionDDL string

// MediaMissingFKsDDL is the verbatim DDL of 024_media_missing_fks.sql —
// referential constraints on the media tables (audit 2026-12-23, ticket 06).
//
//go:embed 024_media_missing_fks.sql
var MediaMissingFKsDDL string

// MediaTimestampsConvergeDDL is the verbatim DDL of
// 025_media_timestamps_converge.sql — TIMESTAMPTZ backfill, NOT NULL and sync
// trigger (audit 2026-12-23, ticket 07).
//
//go:embed 025_media_timestamps_converge.sql
var MediaTimestampsConvergeDDL string

// MediaTimestampsDropTextDDL is the verbatim DDL of
// 026_media_timestamps_drop_text.sql — contract phase of the media timestamps:
// drops the legacy TEXT siblings of the *_ts mirrors and converts the remaining
// TEXT timestamps to TIMESTAMPTZ (audit 2026-12-23, ticket 07).
//
//go:embed 026_media_timestamps_drop_text.sql
var MediaTimestampsDropTextDDL string

// MediaDropLegacyEmbeddingColumnsDDL is the verbatim DDL of
// 027_media_drop_legacy_embedding_columns.sql — drops the retired JSON
// embedding columns in favour of media_embeddings (audit 2026-12-23, ticket 07).
//
//go:embed 027_media_drop_legacy_embedding_columns.sql
var MediaDropLegacyEmbeddingColumnsDDL string

// MediaChecksAndJSONDDL is the verbatim DDL of 028_media_checks_and_json.sql —
// domain CHECK constraints and JSON validity (audit 2026-12-23, ticket 11).
//
//go:embed 028_media_checks_and_json.sql
var MediaChecksAndJSONDDL string

// MediaIndexHygieneDDL is the verbatim DDL of 029_media_index_hygiene.sql —
// drops confirmed duplicate/redundant indexes (audit 2026-12-23, ticket 14).
//
//go:embed 029_media_index_hygiene.sql
var MediaIndexHygieneDDL string

// MediaBooleanColumnsDDL is the verbatim DDL of 030_media_boolean_columns.sql —
// converts the four SMALLINT 0/1 flags to native BOOLEAN (audit 2026-12-23,
// ticket 11).
//
//go:embed 030_media_boolean_columns.sql
var MediaBooleanColumnsDDL string

// MediaOutboxStatusSupersededDDL is the verbatim DDL of
// 031_outbox_status_superseded.sql — extends the outbox status CHECK with the
// canonical 'superseded'/'dead' statuses (audit 2026-12-23, ticket 11).
//
//go:embed 031_outbox_status_superseded.sql
var MediaOutboxStatusSupersededDDL string

// MediaSchemaMigrationsDDL is the verbatim DDL of
// migrations/postgres/014_media_schema_migrations.sql — the PostgreSQL media
// migration ledger (PLANE_INVENTORY.md D2). RunMediaMigrations creates this
// table first, then records every applied migration with its SHA-256.
//
//go:embed 014_media_schema_migrations.sql
var MediaSchemaMigrationsDDL string

// MediaMigration is one embedded PostgreSQL media migration together with the
// ledger identity RunMediaMigrations records for it.
type MediaMigration struct {
	Version  int
	Filename string
	DDL      string
}

// MediaSchemaMigrationsMigration is the ledger bootstrap itself. It is applied
// before the ordered domain migrations and recorded like any other entry, so
// the ledger answers for its own presence too.
var MediaSchemaMigrationsMigration = MediaMigration{
	Version:  14,
	Filename: "014_media_schema_migrations.sql",
	DDL:      MediaSchemaMigrationsDDL,
}

// MediaSelfBootstrapMigrations is the canonical ORDERED migration registry for
// the media PostgreSQL domain. MediaSelfBootstrapDDL is derived from it, so a
// new migration cannot be embedded in one list and forgotten in the other.
//
// Order contract (pinned by embed_ddl_contract_test.go):
//   - 002 before 009: 002's CREATE TABLE IF NOT EXISTS cannot converge a
//     database that already carries the retired face columns; only 009's
//     DROP converges the shape, so 009 must come last.
//   - 005_media_booleans.sql is a deliberate skeleton and stays UNWIRED
//     (BASELINE_PLAN.md §7) until the owning table is mutated.
//   - 010/011 are deliberate absences: deployment-managed one-shots
//     (010 is NOT idempotent — DROP/RENAME have no IF EXISTS — and cannot
//     live in a re-runnable self-bootstrap list; 011 follows the same
//     policy). Production applies them in the deployment migration step.
//   - 012/013 are idempotent CONVERGENCE migrations and run LAST: each one
//     probes columns of the tables 001/006 create (legacy_file_md5,
//     thumb_url), so it must be applied after them.
var MediaSelfBootstrapMigrations = []MediaMigration{
	{Version: 1, Filename: "001_media_schema.sql", DDL: MediaSchemaDDL},
	{Version: 2, Filename: "002_media_vector_surfaces.sql", DDL: MediaVectorSurfacesDDL},
	{Version: 3, Filename: "003_media_hnsw_indexes.sql", DDL: MediaHNSWIndexesDDL},
	{Version: 4, Filename: "004_media_timestamps_timestamptz.sql", DDL: MediaTimestampsTimestamptzDDL},
	{Version: 6, Filename: "006_media_asset_versions.sql", DDL: MediaAssetVersionsDDL},
	{Version: 7, Filename: "007_media_clip_folders.sql", DDL: MediaClipFoldersDDL},
	{Version: 8, Filename: "008_media_asset_processing.sql", DDL: MediaAssetProcessingDDL},
	{Version: 9, Filename: "009_drop_media_asset_faces.sql", DDL: MediaDropAssetFacesDDL},
	{Version: 12, Filename: "012_media_legacy_file_md5_converge.sql", DDL: MediaLegacyFileMd5ConvergeDDL},
	{Version: 13, Filename: "013_media_thumb_url_contract.sql", DDL: MediaThumbURLContractDDL},
	{Version: 15, Filename: "015_clip_render_cache.sql", DDL: MediaClipRenderCacheDDL},
	{Version: 16, Filename: "016_localized_render_reuse.sql", DDL: MediaLocalizedRenderReuseDDL},
	{Version: 17, Filename: "017_media_autovacuum.sql", DDL: MediaAutovacuumDDL},
	{Version: 18, Filename: "018_duplicate_index_cleanup.sql", DDL: MediaDuplicateIndexCleanupDDL},
	{Version: 19, Filename: "019_media_autovacuum_hot_tables.sql", DDL: MediaAutovacuumHotTablesDDL},
	{Version: 20, Filename: "020_localized_render_reuse_copy_certificate.sql", DDL: MediaLocalizedRenderReuseCopyCertificateDDL},
	{Version: 22, Filename: "022_media_folder_edges.sql", DDL: MediaFolderEdgesDDL},
	{Version: 23, Filename: "023_media_registry_events_retention.sql", DDL: MediaRegistryEventsRetentionDDL},
	{Version: 24, Filename: "024_media_missing_fks.sql", DDL: MediaMissingFKsDDL},
	{Version: 25, Filename: "025_media_timestamps_converge.sql", DDL: MediaTimestampsConvergeDDL},
	{Version: 26, Filename: "026_media_timestamps_drop_text.sql", DDL: MediaTimestampsDropTextDDL},
	{Version: 27, Filename: "027_media_drop_legacy_embedding_columns.sql", DDL: MediaDropLegacyEmbeddingColumnsDDL},
	{Version: 28, Filename: "028_media_checks_and_json.sql", DDL: MediaChecksAndJSONDDL},
	{Version: 29, Filename: "029_media_index_hygiene.sql", DDL: MediaIndexHygieneDDL},
	{Version: 30, Filename: "030_media_boolean_columns.sql", DDL: MediaBooleanColumnsDDL},
	{Version: 31, Filename: "031_outbox_status_superseded.sql", DDL: MediaOutboxStatusSupersededDDL},
}

// MediaSelfBootstrapDDL is the canonical ORDERED self-bootstrap sequence for
// the media PostgreSQL domain (migration-museum audit point 9: with
// CREATE TABLE IF NOT EXISTS everywhere, application order is part of the
// contract, and hand-copied per-site lists are how a runner silently applies
// only a prefix of it). Every self-bootstrapping call site iterates THIS list
// instead of spelling its own:
//
//   - internal/platform/postgres/media/testmain_test.go::applyMediaMigrations
//   - internal/platform/postgres/media/backfill.go::RunMediaBackfill
//   - cmd/admin/internal/backfill/media_enrichment.go (previously applied only
//     001–003+009, leaving a fresh database without the 004 _ts columns that
//     the dual-writers write)
//
// Order contract (pinned by embed_ddl_contract_test.go):
//   - 002 before 009: 002's CREATE TABLE IF NOT EXISTS cannot converge a
//     database that already carries the retired face columns; only 009's
//     DROP converges the shape, so 009 must come last.
//   - 005_media_booleans.sql is a deliberate skeleton and stays UNWIRED
//     (BASELINE_PLAN.md §7) until the owning table is mutated.
//   - 010/011 are deliberate absences: deployment-managed one-shots
//     (010 is NOT idempotent — DROP/RENAME have no IF EXISTS — and cannot
//     live in a re-runnable self-bootstrap list; 011 follows the same
//     policy). Production applies them in the deployment migration step.
//   - 012/013 are idempotent CONVERGENCE migrations and run LAST: each one
//     probes columns of the tables 001/006 create (legacy_file_md5,
//     thumb_url), so it must be applied after them.
var MediaSelfBootstrapDDL = mediaSelfBootstrapDDL()

func mediaSelfBootstrapDDL() []string {
	out := make([]string, 0, len(MediaSelfBootstrapMigrations))
	for _, m := range MediaSelfBootstrapMigrations {
		out = append(out, m.DDL)
	}
	return out
}
