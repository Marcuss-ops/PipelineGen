package overlayproject

import (
	"strings"
	"testing"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func typingRequest(mode, assetID string) contract.GenerateRequest {
	return contract.GenerateRequest{
		RevealSchedules: []scriptpkg.OverlayRevealSchedule{{
			VisualID: "phrase", MotionID: "date_typewriter_month_strike", FPSNum: 24, FPSDen: 1,
			PlanFingerprint: "sealed-plan-sha",
			Clusters: []scriptpkg.OverlayRevealCluster{
				{VisualID: "phrase", ClusterIndex: 0, Frame: 24},
				{VisualID: "phrase", ClusterIndex: 1, Frame: 25}, // inside the gap
				{VisualID: "phrase", ClusterIndex: 2, Frame: 48},
				{VisualID: "phrase", ClusterIndex: 3, Frame: 96},
				{VisualID: "phrase", ClusterIndex: 4, Frame: 132}, // outside the visible window
			},
		}},
		AudioConfig: contract.AudioConfig{TypingSoundMode: mode, TypingSoundAssetID: assetID},
	}
}

func typingPlan(motion string) *capmodel.OverlayPlan {
	return &capmodel.OverlayPlan{Fingerprint: "sealed-plan-sha", FPSNum: 24, FPSDen: 1, Items: []capmodel.OverlayItem{
		{ID: "phrase", Kind: "number", TemplateID: "TIMELINE_DATE_CARD", MotionID: motion, StartMs: 1_000, EndMs: 5_000, StartUS: 1_000_000, DurationUS: 4_000_000},
	}}
}

func TestTypingSoundRejectsStaleOrMismatchedRevealSchedule(t *testing.T) {
	req := typingRequest("fixed", "key")
	req.RevealSchedules[0].PlanFingerprint = "stale-plan-sha"
	if _, err := OverlaySFXIntentsForPlan(req, typingPlan("date_typewriter_month_strike"), []string{"key"}); err == nil || !strings.Contains(err.Error(), "fingerprint") {
		t.Fatalf("stale reveal schedule must be rejected: %v", err)
	}
	req = typingRequest("fixed", "key")
	req.RevealSchedules[0].FPSNum = 30
	if _, err := OverlaySFXIntentsForPlan(req, typingPlan("date_typewriter_month_strike"), []string{"key"}); err == nil || !strings.Contains(err.Error(), "frame rate") {
		t.Fatalf("mismatched reveal frame rate must be rejected: %v", err)
	}
	req = typingRequest("fixed", "key")
	req.RevealSchedules[0].Clusters[0].VisualID = "other-visual"
	if _, err := OverlaySFXIntentsForPlan(req, typingPlan("date_typewriter_month_strike"), []string{"key"}); err == nil || !strings.Contains(err.Error(), "cluster belongs") {
		t.Fatalf("foreign reveal cluster must be rejected: %v", err)
	}
}

func TestTypingSoundFollowsRevealFrames(t *testing.T) {
	intents, err := OverlaySFXIntentsForPlan(typingRequest("fixed", "key-click"), typingPlan("date_typewriter_month_strike"), []string{"whoosh"})
	if err != nil {
		t.Fatal(err)
	}
	if len(intents) != 3 {
		t.Fatalf("only visible clusters outside the min gap may score, got %+v", intents)
	}
	if intents[0].AtMS != 1_000 || intents[1].AtMS != 2_000 || intents[2].AtMS != 4_000 {
		t.Fatalf("cue must start on the frame the cluster becomes visible: %+v", intents)
	}
	for _, intent := range intents {
		if intent.AssetID != "key-click" || intent.DurationMS != overlayTypingCueDurationMS {
			t.Fatalf("typing cue lost its typed asset/length: %+v", intent)
		}
	}
}

func TestTypingSoundAutoSkipsUnindexedFamilyWithoutWhooshFallback(t *testing.T) {
	intents, err := OverlaySFXIntentsForPlan(typingRequest("auto", ""), typingPlan("date_typewriter_month_strike"), []string{"whoosh"})
	if err != nil {
		t.Fatal(err)
	}
	if len(intents) != 0 {
		t.Fatalf("auto with no typing asset must skip, got %+v", intents)
	}
	family := map[string][]string{string(scriptpkg.SFXFamilyTyping): {"typing-key"}}
	intents, err = OverlayGroupSFXIntentsForPlan(typingRequest("auto", ""), typingPlan("date_typewriter_month_strike"), []string{"whoosh"}, family)
	if err != nil || len(intents) != 3 || intents[0].AssetID != "typing-key" {
		t.Fatalf("indexed typing family must be used: %+v %v", intents, err)
	}
}

func TestTypingSoundRejectsNonTypewriterAndMotionMismatch(t *testing.T) {
	intents, err := OverlaySFXIntentsForPlan(typingRequest("fixed", "key"), typingPlan("date_didone_fade"), []string{"key"})
	if err != nil || len(intents) != 0 {
		t.Fatalf("non-typewriter motion must never score: %+v %v", intents, err)
	}
	_, err = OverlaySFXIntentsForPlan(typingRequest("fixed", "key"), typingPlan("date_typewriter_month_strike"), []string{"key"})
	// The schedule in the fixture names the same motion, so this must pass.
	if err != nil {
		t.Fatal(err)
	}
	req := typingRequest("fixed", "key")
	req.RevealSchedules[0].MotionID = "date_didone_fade"
	_, err = OverlaySFXIntentsForPlan(req, typingPlan("date_typewriter_month_strike"), []string{"key"})
	if err == nil || !strings.Contains(err.Error(), "does not match sealed motion") {
		t.Fatalf("schedule/plan motion mismatch must fail closed: %v", err)
	}
}

func TestTypingSoundFollowsTypewriterLeafInsideChain(t *testing.T) {
	req := typingRequest("fixed", "key-click")
	req.RevealSchedules[0].VisualID = "chain-1:seg1"
	for i := range req.RevealSchedules[0].Clusters {
		req.RevealSchedules[0].Clusters[i].VisualID = "chain-1:seg1"
	}
	plan := typingPlan("fade")
	plan.Items = []capmodel.OverlayItem{{
		ID: "chain-1", Kind: string(capmodel.KindPhraseChain), TemplateID: string(capmodel.TemplatePhraseChain),
		StartMs: 0, EndMs: 6_000, StartUS: 0, DurationUS: 6_000_000,
		ChainSegments: []capmodel.ChainSegment{
			{Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE", MotionID: "fade", StartUS: 0, DurationUS: 2_000_000},
			{Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE", MotionID: "date_typewriter_month_strike", StartUS: 2_000_000, DurationUS: 4_000_000},
		},
	}}
	intents, err := OverlaySFXIntentsForPlan(req, plan, []string{"key-click"})
	if err != nil {
		t.Fatal(err)
	}
	if len(intents) != 3 {
		t.Fatalf("chain leaf reveal clusters should produce three cues, got %+v", intents)
	}
	if intents[0].AtMS != 2_000 || intents[2].AtMS != 5_500 {
		t.Fatalf("chain leaf cues must use the leaf's absolute window: %+v", intents)
	}
}
