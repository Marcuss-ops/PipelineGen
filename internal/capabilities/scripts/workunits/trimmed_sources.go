package workunits

// trimmed_sources.go applies the small-change CF-03 contract: the payload
// supplies an already-trimmed asset for a source clip. The renderer consumes
// the whole replacement asset, so video, audio, subtitles, SFX and transitions
// stay on one timeline without any internal retiming.

import (
	"fmt"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	kernelasset "github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
)

// ApplyTrimmedSources swaps declared source clips for their pre-trimmed
// replacements and seals each affected scene to the replacement duration.
// Unknown or unused declarations fail closed: a typo must not silently ship
// the original, untrimmed clip.
func ApplyTrimmedSources(req contract.GenerateRequest, scenes []contract.Scene) ([]contract.AppliedTrimmedSource, error) {
	spec := req.ClipSilenceEdges
	if spec == nil || len(spec.TrimmedSources) == 0 {
		return nil, nil
	}
	if spec.Mode != "edges" {
		return nil, fmt.Errorf("clip_silence_edges.trimmed_sources requires mode=edges")
	}
	used := make(map[string]bool, len(spec.TrimmedSources))
	receipts := make([]contract.AppliedTrimmedSource, 0, len(spec.TrimmedSources))
	for i := range scenes {
		scene := &scenes[i]
		var sceneDuration int64
		mixedDurations := false
		var sceneReplacements []contract.AppliedTrimmedSource
		seen := make(map[*contract.ClipReference]bool)
		swap := func(clip *contract.ClipReference) {
			if clip == nil || seen[clip] {
				return
			}
			seen[clip] = true
			trimmed, ok := spec.TrimmedSources[clip.ID]
			if !ok {
				return
			}
			originalID := clip.ID
			clip.ID = trimmed.AssetID
			clip.DurationUS = trimmed.DurationUS
			clip.Duration = float64(trimmed.DurationUS) / 1_000_000
			clip.DurationSource = kernelasset.DurationProvider
			used[originalID] = true
			sceneReplacements = append(sceneReplacements, contract.AppliedTrimmedSource{
				OriginalAssetID: originalID,
				TrimmedAssetID:  trimmed.AssetID,
				DurationUS:      trimmed.DurationUS,
				SceneID:         scene.ID,
			})
			if sceneDuration == 0 {
				sceneDuration = trimmed.DurationUS
			} else if sceneDuration != trimmed.DurationUS {
				mixedDurations = true
			}
		}
		for _, clip := range scene.Clips {
			swap(clip)
		}
		swap(scene.Clip)
		if len(sceneReplacements) == 0 {
			continue
		}
		if mixedDurations {
			return nil, fmt.Errorf("scene %s declares trimmed sources with different durations; retiming is not supported", scene.ID)
		}
		if sceneDuration <= 0 {
			return nil, fmt.Errorf("trimmed source for scene %s has non-positive duration", scene.ID)
		}
		// The whole trimmed asset is authoritative: no residual source window.
		if scene.FixedPlayback != nil {
			scene.FixedPlayback.UseFullClip = true
			scene.FixedPlayback.SourceInMS = 0
			scene.FixedPlayback.SourceOutMS = 0
		}
		scene.DurationUS = sceneDuration
		scene.DurationMS = sceneDuration / 1000
		for j := range scene.AudioIntents {
			if repl, ok := spec.TrimmedSources[scene.AudioIntents[j].ClipAssetID]; ok {
				scene.AudioIntents[j].ClipAssetID = repl.AssetID
				scene.AudioIntents[j].SourceDurationUS = repl.DurationUS
			}
		}
		if repl, ok := spec.TrimmedSources[scene.Audio.ClipAssetID]; ok {
			scene.Audio.ClipAssetID = repl.AssetID
			scene.Audio.SourceDurationUS = repl.DurationUS
		}
		receipts = append(receipts, sceneReplacements...)
	}
	for original := range spec.TrimmedSources {
		if !used[original] {
			return nil, fmt.Errorf("clip_silence_edges.trimmed_sources[%s] was not found in the scene plan", original)
		}
	}
	return receipts, nil
}

// ValidateTrimmedSourceReceipts checks that every declared replacement was
// applied and carries a consistent duration. It is used by the result gate.
func ValidateTrimmedSourceReceipts(spec *contract.GenerateRequest, receipts []contract.AppliedTrimmedSource) error {
	if spec == nil || spec.ClipSilenceEdges == nil || len(spec.ClipSilenceEdges.TrimmedSources) == 0 {
		return nil
	}
	if len(receipts) != len(spec.ClipSilenceEdges.TrimmedSources) {
		return fmt.Errorf("trimmed sources: applied %d of %d declared", len(receipts), len(spec.ClipSilenceEdges.TrimmedSources))
	}
	seen := make(map[string]bool, len(receipts))
	for _, receipt := range receipts {
		if seen[receipt.OriginalAssetID] {
			return fmt.Errorf("trimmed sources: duplicate receipt for %s", receipt.OriginalAssetID)
		}
		seen[receipt.OriginalAssetID] = true
		want, ok := spec.ClipSilenceEdges.TrimmedSources[receipt.OriginalAssetID]
		if !ok || receipt.TrimmedAssetID != want.AssetID || receipt.DurationUS != want.DurationUS || strings.TrimSpace(receipt.SceneID) == "" {
			return fmt.Errorf("trimmed sources: inconsistent receipt for %s", receipt.OriginalAssetID)
		}
	}
	return nil
}
