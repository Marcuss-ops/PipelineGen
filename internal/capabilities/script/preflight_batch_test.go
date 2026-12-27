package script

import (
	"context"
	"fmt"
	"testing"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

type batchAssetReader struct {
	singleCalls int
	batchCalls  int
}

func (r *batchAssetReader) PreflightAssetFacts(_ context.Context, clipID string) (AssetPreflightFact, bool, error) {
	r.singleCalls++
	return AssetPreflightFact{ClipID: clipID, MediaType: "video", LifecycleState: "ACTIVE", AssetState: "READY"}, true, nil
}

func (r *batchAssetReader) PreflightAssetFactsBatch(_ context.Context, ids []string) (map[string]AssetPreflightFact, error) {
	r.batchCalls++
	out := make(map[string]AssetPreflightFact, len(ids))
	for _, id := range ids {
		out[id] = AssetPreflightFact{ClipID: id, MediaType: "video", LifecycleState: "ACTIVE", AssetState: "READY"}
	}
	return out, nil
}

type batchSubtitleProber struct {
	singleCalls int
	batchCalls  int
}

func (p *batchSubtitleProber) ProbeClipSubtitle(_ context.Context, _, _ string) error {
	p.singleCalls++
	return nil
}

func (p *batchSubtitleProber) ProbeClipSubtitleWindows(_ context.Context, reqs []SubtitleProbeRequest) (map[string]error, error) {
	p.batchCalls++
	return map[string]error{}, nil
}

func TestCheckPreflightAssetsUsesSingleBatchCall(t *testing.T) {
	reader := &batchAssetReader{}
	h := &HandlerGenerate{preflightAssets: reader}
	reqs := make([]scriptpkg.ClipRequirement, 0, 50)
	for i := 0; i < 50; i++ {
		reqs = append(reqs, scriptpkg.ClipRequirement{ClipID: fmt.Sprintf("clip-%02d", i)})
	}
	checks := h.checkPreflightAssets(context.Background(), reqs)
	if len(checks) != 50 {
		t.Fatalf("checks = %d, want 50", len(checks))
	}
	if reader.batchCalls != 1 || reader.singleCalls != 0 {
		t.Fatalf("batch=%d single=%d, want 1 batch call and 0 single calls", reader.batchCalls, reader.singleCalls)
	}
}

func TestCollectPreflightSubtitlesUsesBatchAndDeduplicates(t *testing.T) {
	prober := &batchSubtitleProber{}
	h := &HandlerGenerate{preflightSubtitles: prober}
	reqs := []scriptpkg.ClipRequirement{
		{ClipID: "clip-1", NeedSpeech: true, SubtitleLanguages: []string{"it", "en"}},
		{ClipID: "clip-1", NeedSpeech: true, SubtitleLanguages: []string{"it"}},
	}
	var report preflightReport
	checks := []assetPreflightCheck{{ClipID: "clip-1"}, {ClipID: "clip-1"}}
	h.collectPreflightSubtitles(context.Background(), reqs, checks, &report)
	if prober.batchCalls != 1 {
		t.Fatalf("batch calls = %d, want 1", prober.batchCalls)
	}
	if prober.singleCalls != 0 {
		t.Fatalf("single calls = %d, want 0", prober.singleCalls)
	}
}

var _ scriptgen.ClipSubtitleProber = (*batchSubtitleProber)(nil)
