// cmd/admin/subcommands.go — subcommand registry and dispatcher
package main

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/Marcuss-ops/PipelineGen/cmd/admin/internal/audit"
	"github.com/Marcuss-ops/PipelineGen/cmd/admin/internal/backfill"
	"github.com/Marcuss-ops/PipelineGen/cmd/admin/internal/cleanup"
	"github.com/Marcuss-ops/PipelineGen/cmd/admin/internal/database"
	"github.com/Marcuss-ops/PipelineGen/cmd/admin/internal/doctor"
	"github.com/Marcuss-ops/PipelineGen/cmd/admin/internal/drive"
	"github.com/Marcuss-ops/PipelineGen/cmd/admin/internal/entityimages"
	"github.com/Marcuss-ops/PipelineGen/cmd/admin/internal/maintenance"
	adminoutbox "github.com/Marcuss-ops/PipelineGen/cmd/admin/internal/outbox"
	"github.com/Marcuss-ops/PipelineGen/cmd/admin/internal/rendering"
	"github.com/Marcuss-ops/PipelineGen/cmd/admin/internal/soundeffects"
)

var errUnknownCommand = errors.New("unknown command")

type commandHandler func([]string) error

func withTimeout(f func(context.Context, []string) error, timeout time.Duration) commandHandler {
	return func(args []string) error {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		return f(ctx, args)
	}
}

var commandRegistry = map[string]commandHandler{
	"delete-clip-by-drive-file":      cleanup.RunDeleteClipByDriveFile,
	"apply-asset-metadata":           maintenance.RunApplyAssetMetadata,
	"audit-matt-damon-assets":        audit.RunMattDamonAssetsAudit,
	"apply-asset-metadata-batch":     maintenance.RunApplyAssetMetadataBatch,
	"media-backend-status":           maintenance.RunMediaBackendStatus,
	"patch-asset-metadata-batch":     maintenance.RunPatchAssetMetadataBatch,
	"apply-additional-sound-effects": soundeffects.RunApplyAdditionalSoundEffects,
	"backfill-asset-embeddings":      backfill.RunBackfillAssetEmbeddings,
	"backfill-embedding-contract":    backfill.RunBackfillEmbeddingContract,
	"backfill-clip-folder-path":      backfill.RunBackfillClipFolderPath,
	"backfill-media-asset-sources":   backfill.RunBackfillMediaAssetSources,
	"backfill-media-durations":       backfill.RunBackfillMediaDurations,
	"backfill-media-postgres":        backfill.RunMediaBackfillPostgres,
	"backfill-media-enrichment":      backfill.RunMediaEnrichmentBackfill,
	"backfill-missing":               backfill.RunBackfillMissing,
	"backfill-payload-hash":          backfill.RunBackfillPayloadHash,
	"backfill-provider-timestamps":   backfill.RunBackfillProviderTimestamps,
	"backfill-source-url-metadata":   backfill.RunBackfillSourceURLMetadata,
	"benchmark":                      rendering.RunBenchmark,
	"broken-references":              audit.RunBrokenReferences,
	"check-drive-names":              drive.RunCheckDriveNames,
	"reconcile-clip-drive":           drive.RunReconcileClipDrive,
	"clip-drive-audit":               audit.RunClipDriveAudit,
	"clip-drive-orphan-cleanup":      audit.RunClipDriveOrphanCleanup,
	"check-indexed-ids":              audit.RunCheckIndexedIds,
	"classify-sound-effects":         soundeffects.RunClassifySoundEffects,
	"cleanup-all-orphans":            cleanup.RunCleanupAllOrphans,
	"cleanup-stock-orphans":          cleanup.RunCleanupStockOrphans,
	"cleanup-delete-folders":         cleanup.RunDeleteSpecificFolders,
	"cleanup-test-youtube":           cleanup.RunTestYouTube,
	"control-plane-verify":           maintenance.RunControlPlaneVerify,
	"db":                             database.RunDB,
	"db-backup":                      withTimeout(database.RunDBBackup, 15*time.Minute),
	"db-backup-postgres":             withTimeout(database.RunDBBackupPostgres, 30*time.Minute),
	"db-check":                       withTimeout(database.RunDBCheck, 5*time.Minute),
	"db-doctor":                      withTimeout(database.RunDBDoctor, 10*time.Minute),
	"db-migrations":                  withTimeout(database.RunDBMigrations, 5*time.Minute),
	"db-migrate":                     withTimeout(database.RunDBMigrate, 30*time.Minute),
	"db-restore":                     withTimeout(database.RunDBRestore, 15*time.Minute),
	"db-rotate":                      withTimeout(database.RunDBRotate, 5*time.Minute),
	"db-retention":                   withTimeout(database.RunDBRetention, 30*time.Minute),
	"db-move-telemetry":              withTimeout(database.RunDBMoveTelemetry, 30*time.Minute),
	"db-verify-clip-folders":         withTimeout(database.RunDBVerifyClipFolders, 15*time.Minute),
	"db-quality":                     withTimeout(database.RunDBQuality, 5*time.Minute),
	"db-status":                      withTimeout(database.RunDBStatus, 5*time.Minute),
	"doctor":                         doctor.RunDoctor,
	"delete-drive-images":            cleanup.RunDeleteDriveImages,
	"download-sound-effects":         soundeffects.RunDownloadSoundEffects,
	"drive-bootstrap":                drive.RunDriveBootstrap,
	"drive-doctor":                   drive.RunDriveDoctor,
	"drive-reconcile":                drive.RunDriveReconcile,
	"drive-create-folder":            drive.RunDriveCreateFolder,
	"drive-empty-trash":              drive.RunEmptyDriveTrash,
	"drive-ls":                       drive.RunDriveLS,
	"drive-mv":                       drive.RunDriveMV,
	"drive-rename":                   drive.RunDriveRename,
	"export-sound-effects-metadata":  soundeffects.RunExportSoundEffectsMetadata,
	"entity-images-import":           withTimeout(entityimages.RunEntityImagesImport, 60*time.Minute),
	"folder-path-backfill":           backfill.RunFolderPathBackfill,
	"gen-api-docs":                   rendering.RunGenAPIDocs,
	"index-drive-clip":               drive.RunIndexDriveClip,
	"onboard-folder":                 drive.RunOnboardFolder,
	"ingest-stock-folder":            drive.RunIngestStockFolder,
	"import-clip-manifest":           drive.RunImportClipManifest,
	"rehydrate-clip":                 drive.RunRehydrateClip,
	"index-provided-sound-effects":   soundeffects.RunIndexProvidedSoundEffects,
	"index-sound-effects-drive":      soundeffects.RunIndexSoundEffectsDrive,
	"job-timings":                    maintenance.RunJobTimings,
	"keep-drive-folder-files":        drive.RunKeepDriveFolderFiles,
	"list-drive-folder":              drive.RunListDriveFolder,
	"normalize-sound-effects-drive":  soundeffects.RunNormalizeSoundEffectsDrive,
	"outbox-replay":                  adminoutbox.RunReplayDeadLetter,
	"media-embeddings-prune":         maintenance.RunPruneDeadEmbeddings,
	"flatten-images-drive":           cleanup.RunFlattenImagesDrive,
	"images-catalog-cleanup":         maintenance.RunImagesCatalogCleanup,
	"organize-drive-folder":          cleanup.RunOrganizeDriveFolder,
	"organize-foley-drive":           soundeffects.RunOrganizeFoleyDrive,
	"organize-sound-effects-drive":   soundeffects.RunOrganizeSoundEffectsDrive,
	"performance-backfill":           maintenance.RunPerformanceBackfill,
	"performance-cold-warm":          maintenance.RunPerformanceColdWarmReport,
	"performance-report":             maintenance.RunPerformanceReport,
	"failure-denominators":           maintenance.RunFailureDenominators,
	"reachability-graph":             audit.RunReachabilityGraph,
	"reconcile-drive-identities":     drive.RunReconcileDriveIdentities,
	"reconcile-orphaned-runs":        maintenance.RunReconcileOrphanedRuns,
	"register-editorial-assets":      withTimeout(maintenance.RunRegisterEditorialAssets, 2*time.Minute),
	"remove-drive-folder-recursive":  drive.RunRemoveDriveFolderRecursive,
	"repair-drive-links":             audit.RunRepairDriveLinks,
	"repair-stock-metadata":          audit.RunRepairStockMetadata,
	"reorganize-and-index-sfx":       soundeffects.RunReorganizeAndIndexSFX,
	"reset-video-ai":                 maintenance.RunResetVideoAI,
	"search-drive":                   drive.RunSearchDrive,
	"stock-reset":                    maintenance.RunResetStockDrive,
	"sync-drive-folder":              drive.RunSyncDriveFolder,
	"sync-outros":                    maintenance.RunSyncOutros,
	"text-tracks-align-cues":         backfill.RunTextTracksAlignCues,
	"text-tracks-backfill":           backfill.RunTextTracksBackfill,
	"transcript-cues-backfill":       backfill.RunTranscriptCuesBackfill,
	"trash-drive-files":              drive.RunTrashDriveFiles,
	"restore-drive-files":            drive.RunRestoreDriveFiles,
	"trim-sound-effects":             soundeffects.RunTrimSoundEffects,
	"unify-catalogs":                 maintenance.RunUnifyCatalogs,
	"upload-drive-file":              drive.RunUploadDriveFile,
	"zombie-sweep":                   cleanup.RunZombieSweep,
}

func dispatchSubcommand(name string, args []string) error {
	handler, ok := commandRegistry[name]
	if !ok {
		return errUnknownCommand
	}
	return handler(args)
}

func printUsage() {
	fmt.Println("Available commands:")
	names := make([]string, 0, len(commandRegistry))
	for name := range commandRegistry {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		fmt.Printf("  %s\n", name)
	}
}
