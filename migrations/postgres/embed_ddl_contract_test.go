package migration

import (
	"strings"
	"testing"
)

// TestMediaSelfBootstrapDDLOrderContract pins the canonical self-bootstrap
// order for the media PostgreSQL domain (migration-museum audit point 9).
// Application order is part of the contract because 002 uses
// CREATE TABLE IF NOT EXISTS: on a database that already carries the retired
// face descriptor columns, only 009's DROP converges the shape, so 009 must
// be applied AFTER 002 — a hand-copied runner list that omits or reorders it
// reintroduces dead columns on every fresh database it bootstraps.
// TestLocalizedRenderReuseCopyCertificateCoversEveryField pins the migration to
// the fields ReusedRenderArtifact persists. A column silently dropped here would
// make the cache write fail at runtime on the first warm run.
func TestLocalizedRenderReuseCopyCertificateCoversEveryField(t *testing.T) {
	for _, column := range []string{
		"frame_count", "duration_us", "profile_id", "copy_eligible",
		"first_frame_keyframe", "closed_gop", "extradata_sha256",
	} {
		if !strings.Contains(MediaLocalizedRenderReuseCopyCertificateDDL, "ADD COLUMN IF NOT EXISTS "+column) {
			t.Fatalf("020_localized_render_reuse_copy_certificate.sql is missing column %q", column)
		}
	}
}

func TestMediaSelfBootstrapDDLOrderContract(t *testing.T) {
	want := []string{
		MediaSchemaDDL,                              // 001_media_schema.sql
		MediaVectorSurfacesDDL,                      // 002_media_vector_surfaces.sql
		MediaHNSWIndexesDDL,                         // 003_media_hnsw_indexes.sql
		MediaTimestampsTimestamptzDDL,               // 004_media_timestamps_timestamptz.sql
		MediaAssetVersionsDDL,                       // 006_media_asset_versions.sql
		MediaClipFoldersDDL,                         // 007_media_clip_folders.sql
		MediaAssetProcessingDDL,                     // 008_media_asset_processing.sql
		MediaDropAssetFacesDDL,                      // 009_drop_media_asset_faces.sql — after 002
		MediaLegacyFileMd5ConvergeDDL,               // 012_media_legacy_file_md5_converge.sql
		MediaThumbURLContractDDL,                    // 013_media_thumb_url_contract.sql
		MediaClipRenderCacheDDL,                     // 015_clip_render_cache.sql
		MediaLocalizedRenderReuseDDL,                // 016_localized_render_reuse.sql
		MediaAutovacuumDDL,                          // 017_media_autovacuum.sql
		MediaDuplicateIndexCleanupDDL,               // 018_duplicate_index_cleanup.sql — after every index-creating migration
		MediaAutovacuumHotTablesDDL,                 // 019_media_autovacuum_hot_tables.sql — storage tuning, order-independent
		MediaLocalizedRenderReuseCopyCertificateDDL, // 020_localized_render_reuse_copy_certificate.sql — after the table it alters
		MediaFolderEdgesDDL,                         // 022_media_folder_edges.sql — folder hierarchy
		MediaRegistryEventsRetentionDDL,             // 023_media_registry_events_retention.sql
		MediaMissingFKsDDL,                          // 024_media_missing_fks.sql
		MediaTimestampsConvergeDDL,                  // 025_media_timestamps_converge.sql
		MediaTimestampsDropTextDDL,                  // 026_media_timestamps_drop_text.sql
		MediaDropLegacyEmbeddingColumnsDDL,          // 027_media_drop_legacy_embedding_columns.sql
		MediaChecksAndJSONDDL,                       // 028_media_checks_and_json.sql
		MediaIndexHygieneDDL,                        // 029_media_index_hygiene.sql
		MediaBooleanColumnsDDL,                      // 030_media_boolean_columns.sql
		MediaOutboxStatusSupersededDDL,              // 031_outbox_status_superseded.sql
	}
	if len(MediaSelfBootstrapDDL) != len(want) {
		t.Fatalf("MediaSelfBootstrapDDL has %d entries, want %d — new PG media migrations must be embedded AND appended here (010/011-style deployment-managed one-shots excepted, see the var's doc comment)",
			len(MediaSelfBootstrapDDL), len(want))
	}
	for i := range want {
		if MediaSelfBootstrapDDL[i] != want[i] {
			t.Fatalf("MediaSelfBootstrapDDL[%d] diverged from the canonical order — see embed_ddl.go's order contract", i)
		}
	}
	indexOf := func(ddl string) int {
		for i, entry := range MediaSelfBootstrapDDL {
			if entry == ddl {
				return i
			}
		}
		return -1
	}
	// The original structural order (012 -> 013, and 017 -> 018 -> 019 ->
	// 020 -> 022) must be preserved in the prefix; the 023+ hardening
	// migrations (audit 2026-12-23) are appended in ascending version order.
	if indexOf(MediaLegacyFileMd5ConvergeDDL)+1 != indexOf(MediaThumbURLContractDDL) {
		t.Fatal("MediaLegacyFileMd5ConvergeDDL must run directly before the thumb contract")
	}
	ordered := []string{
		MediaTimestampsTimestamptzDDL,
		MediaDuplicateIndexCleanupDDL,
		MediaAutovacuumHotTablesDDL,
		MediaLocalizedRenderReuseCopyCertificateDDL,
		MediaFolderEdgesDDL,
		MediaRegistryEventsRetentionDDL,
		MediaMissingFKsDDL,
		MediaTimestampsConvergeDDL,
		MediaTimestampsDropTextDDL,
		MediaDropLegacyEmbeddingColumnsDDL,
		MediaChecksAndJSONDDL,
		MediaIndexHygieneDDL,
		MediaBooleanColumnsDDL,
		MediaOutboxStatusSupersededDDL,
	}
	prev := -1
	for _, ddl := range ordered {
		idx := indexOf(ddl)
		if idx <= prev {
			t.Fatalf("embedded media migration order broke at index %d (previous %d)", idx, prev)
		}
		prev = idx
	}
}
