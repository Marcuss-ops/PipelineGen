package workunits

import (
	"strings"
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	kernelasset "github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func trimmedRequest(rawID, trimmedID string, durationUS int64) contract.GenerateRequest {
	return contract.GenerateRequest{ClipSilenceEdges: &scriptpkg.ClipSilenceEdgesSpec{
		Mode: "edges",
		TrimmedSources: map[string]scriptpkg.TrimmedSourceAsset{
			rawID: {AssetID: trimmedID, DurationUS: durationUS},
		},
	}}
}

func TestApplyTrimmedSourcesSealsSceneTimeline(t *testing.T) {
	raw := &contract.ClipReference{ID: "raw-clip", DurationUS: 15_000_000}
	req := trimmedRequest(raw.ID, "trimmed-clip", 11_250_000)
	scenes := []contract.Scene{{
		ID:            "scene-1",
		ExecutionMode: scriptpkg.SceneExecutionFixedMedia,
		Clip:          raw,
		Clips:         []*contract.ClipReference{raw},
		FixedPlayback: &scriptpkg.FixedPlaybackPolicy{SourceInMS: 2_000, SourceOutMS: 13_000},
		DurationUS:    15_000_000,
		Audio:         capabilityaudio.AudioIntent{ClipAssetID: "raw-clip"},
		AudioIntents:  []capabilityaudio.AudioIntent{{ClipAssetID: "raw-clip"}},
	}}
	receipts, err := ApplyTrimmedSources(req, scenes)
	if err != nil {
		t.Fatal(err)
	}
	if raw.ID != "trimmed-clip" || raw.DurationUS != 11_250_000 {
		t.Fatalf("clip = %+v", raw)
	}
	if raw.DurationSource != kernelasset.DurationProvider {
		t.Fatalf("duration source = %s", raw.DurationSource)
	}
	if !scenes[0].FixedPlayback.UseFullClip || scenes[0].FixedPlayback.SourceInMS != 0 || scenes[0].FixedPlayback.SourceOutMS != 0 {
		t.Fatalf("playback = %+v", scenes[0].FixedPlayback)
	}
	if scenes[0].DurationUS != 11_250_000 || scenes[0].DurationMS != 11_250 {
		t.Fatalf("duration = %d us / %d ms", scenes[0].DurationUS, scenes[0].DurationMS)
	}
	if scenes[0].Audio.ClipAssetID != "trimmed-clip" || scenes[0].AudioIntents[0].ClipAssetID != "trimmed-clip" {
		t.Fatal("audio intent still points to the untrimmed asset")
	}
	if err := ValidateTrimmedSourceReceipts(&req, receipts); err != nil {
		t.Fatal(err)
	}
}

func TestApplyTrimmedSourcesFailsClosed(t *testing.T) {
	req := trimmedRequest("raw-clip", "trimmed-clip", 11_250_000)
	if _, err := ApplyTrimmedSources(req, []contract.Scene{{ID: "s1"}}); err == nil || !strings.Contains(err.Error(), "was not found") {
		t.Fatalf("unused declaration accepted: %v", err)
	}
	clip := &contract.ClipReference{ID: "raw-clip"}
	bad := trimmedRequest("raw-clip", "trimmed-clip", 11_250_000)
	bad.ClipSilenceEdges.Mode = "report"
	if _, err := ApplyTrimmedSources(bad, []contract.Scene{{ID: "s1", Clip: clip}}); err == nil {
		t.Fatal("report mode applied a trim")
	}
	if err := scriptpkg.ValidateClipSilenceEdges(bad.ClipSilenceEdges); err == nil {
		t.Fatal("report mode with trimmed_sources validated")
	}
}
