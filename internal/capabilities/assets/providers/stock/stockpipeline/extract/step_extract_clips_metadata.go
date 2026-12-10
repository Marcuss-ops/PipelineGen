// Package stockpipeline — step_extract_clips_metadata.go
// (PR-SPLIT-STEP-EXTRACT-CLIPS, August 2026).
//
// Extracted from step_extract_clips.go per godlike/06 SSOT
// one-canonical-owner-per-fact. Owns the timestamp-group metadata
// write + upload logic called by StockExtractClipsStep.Run.
package extract

import (
	"context"
	"errors"
	"fmt"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/assets/providers/stock/stockpipeline/core"
	"io/fs"
	"sort"

	"go.uber.org/zap"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/finalization"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
)

// shortRunFingerprint trims a run fingerprint to the 12 hex chars used by
// artifact filenames elsewhere (readable, still collision-resistant).
func shortRunFingerprint(fp string) string {
	if len(fp) > 12 {
		return fp[:12]
	}
	return fp
}

// timestampGroupBuffer groups published chunks by their Drive leaf name.
type timestampGroupBuffer struct {
	leafName   string
	firstIndex int
	chunks     []core.ChunkState
}

// writeTimestampGroups sorts published chunks by leaf name, writes a
// per-group metadata.json, and uploads it via ArtifactPreparation.
func writeTimestampGroups(
	ctx context.Context,
	runner core.StepRunner,
	in *core.RunInput,
	rootFolderName string,
	resolvedFolderID string,
	groupBuckets map[string]*timestampGroupBuffer,
	artifactPrep finalization.ArtifactPreparationService,
) error {
	if in != nil && in.SkipMetadataUpload {
		// Operator opt-out (RuntimeConfig.SkipMetadataUpload): no
		// per-timestamp-group metadata.json is published. Historically
		// this upload duplicated the run-level metadata.json that
		// stock.publish already puts on Drive, leaving two identical
		// files in the operator's clips folder.
		return nil
	}

	type orderedGroup struct {
		leafName   string
		firstIndex int
		chunks     []core.ChunkState
	}
	ordered := make([]orderedGroup, 0, len(groupBuckets))
	for leafName, bucket := range groupBuckets {
		if bucket == nil || len(bucket.chunks) == 0 {
			continue
		}
		ordered = append(ordered, orderedGroup{
			leafName:   leafName,
			firstIndex: bucket.firstIndex,
			chunks:     append([]core.ChunkState(nil), bucket.chunks...),
		})
	}
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].firstIndex == ordered[j].firstIndex {
			return ordered[i].leafName < ordered[j].leafName
		}
		return ordered[i].firstIndex < ordered[j].firstIndex
	})
	for _, group := range ordered {
		metaPath, metaHash, metaSize, metaErr := core.WriteAndHashMetadata(in, group.chunks, runner.RunFingerprint(), runner.LocalFS())
		if metaErr != nil {
			return fmt.Errorf("%w: parent metadata stage for %s: %w",
				core.ErrStockPublishArtifactFailed, group.leafName, metaErr)
		}
		defer func(p string) {
			if rmErr := runner.LocalFS().Remove(p); rmErr != nil && !errors.Is(rmErr, fs.ErrNotExist) {
				if runner.Log() != nil {
					runner.Log().Warn("orchestrator: stock.extract_clips: failed to remove parent metadata temp file",
						zap.String("path", p), zap.Error(rmErr))
				}
			}
		}(metaPath)

		metaIdem, metaIdemErr := asset.SHA256IdempotencyKey("stock:"+runner.RunFingerprint()+":timestamp-group-metadata:"+group.leafName, metaHash)
		if metaIdemErr != nil {
			return fmt.Errorf("%w: parent metadata idem-key for %s: %w",
				core.ErrStockPublishArtifactFailed, group.leafName, metaIdemErr)
		}
		metaArtifactID := core.TimestampArtifactID(runner.RunFingerprint(), group.firstIndex, "metadata")
		// The run-level metadata.json is the folder manifest. This per-group
		// sidecar used to be a second file with the SAME name in the same
		// folder (observed live: two metadata.json in one run, ticket 06).
		// Stamp it with the run fingerprint so the two are distinguishable and
		// a sibling run cannot collide with it either.
		metaFilename := fmt.Sprintf("metadata_group__%s.json", shortRunFingerprint(runner.RunFingerprint()))
		metaVA := finalization.VerifiedArtifact{
			ArtifactID:         metaArtifactID,
			Kind:               finalization.KindMetadata,
			Filename:           metaFilename,
			MIMEType:           "application/json",
			LocalPath:          metaPath,
			SizeBytes:          metaSize,
			SHA256:             metaHash,
			Requirement:        finalization.ArtifactRequirementRequired,
			IdempotencyKey:     metaIdem,
			RootFolderName:     rootFolderName,
			ResolvedFolderID:   resolvedFolderID,
			RootFolderResolved: in != nil && in.DriveFolderResolved,
			PathLeafName:       group.leafName,
		}
		_, metaPrepErr := core.PrepareStockDriveArtifact(ctx, runner, metaVA, map[string]any{
			"documents_created": 1,
			"assets_generated":  1,
		})
		if metaPrepErr != nil {
			return fmt.Errorf("%w: parent metadata upload for %s (artifact=%s): %w",
				core.ErrStockPublishArtifactFailed, group.leafName, metaArtifactID, metaPrepErr)
		}
	}
	return nil
}
