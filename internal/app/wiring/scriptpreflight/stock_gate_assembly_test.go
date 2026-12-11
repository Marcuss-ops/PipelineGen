package scriptpreflight

import (
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	"github.com/Marcuss-ops/PipelineGen/internal/platform/media/assemblyready"
)

func canonicalStockFacts() assemblyready.VideoFacts {
	return assemblyready.VideoFacts{
		Codec:               "h264",
		Profile:             "high",
		Level:               40,
		Width:               1920,
		Height:              1080,
		PixelFormat:         "yuv420p",
		FPSNum:              24,
		FPSDen:              1,
		SARNum:              1,
		SARDen:              1,
		TimeBaseNum:         1,
		TimeBaseDen:         kernelmedia.CanonicalVideoTimescale,
		ColorRange:          "tv",
		ColorSpace:          "bt709",
		ColorTransfer:       "bt709",
		ColorPrimaries:      "bt709",
		FieldOrder:          "progressive",
		ExtradataSHA256:     kernelmedia.CanonicalVideoExtradataSHA256,
		GOPFrames:           48,
		GOPAligned:          true,
		FirstFrameKeyframe:  true,
		ClosedGOP:           true,
		FirstPacketPTSTime:  0,
		FirstPacketPTSKnown: true,
	}
}

func stockAssetWithFacts(facts assemblyready.VideoFacts) *asset.Asset {
	a := &asset.Asset{ID: "planner:1:0", Metadata: map[string]any{}}
	for key, value := range facts.Metadata() {
		a.Metadata[key] = value
	}
	return a
}

func TestStockAssemblyReadinessIsNilWhenNeverMeasured(t *testing.T) {
	ready, problems := stockAssemblyReadiness(&asset.Asset{ID: "raw", Metadata: map[string]any{}})
	if ready != nil || problems != nil {
		t.Fatalf("readiness = (%v, %v), want (nil, nil) for an unmeasured row", ready, problems)
	}
	if ready, _ := stockAssemblyReadiness(nil); ready != nil {
		t.Fatal("nil asset must be unmeasured")
	}
}

func TestStockAssemblyReadinessAcceptsTheCanonicalLane(t *testing.T) {
	ready, problems := stockAssemblyReadiness(stockAssetWithFacts(canonicalStockFacts()))
	if ready == nil || !*ready {
		t.Fatalf("readiness = %v, want measured true; problems=%v", ready, problems)
	}
	if len(problems) != 0 {
		t.Fatalf("problems = %v, want none", problems)
	}
}

func TestStockAssemblyReadinessNamesTheMeasuredDeficiency(t *testing.T) {
	facts := canonicalStockFacts()
	facts.FirstPacketPTSTime = 0.021
	ready, problems := stockAssemblyReadiness(stockAssetWithFacts(facts))
	if ready == nil || *ready {
		t.Fatalf("readiness = %v, want measured false", ready)
	}
	if joined := strings.Join(problems, "; "); !strings.Contains(joined, "0.021000") {
		t.Fatalf("problems = %q, want the measured PTS", joined)
	}
}
