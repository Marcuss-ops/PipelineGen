package overlayproject

import (
	"testing"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestOverlaySFXGlobalOffProjectsNoCue(t *testing.T) {
	plan := &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{
		{ID: "photo", Kind: "image", TemplateID: "IMAGE_PLAYER", StartMs: 0, EndMs: 2_000, StartUS: 0, DurationUS: 2_000_000},
		{ID: "phrase", Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE", StartMs: 1_000, EndMs: 3_000, StartUS: 1_000_000, DurationUS: 2_000_000},
	}}
	req := contract.GenerateRequest{AudioConfig: contract.AudioConfig{
		OverlaySFXMode:           "off",
		OverlayGroupSFX:          map[string]scriptpkg.GroupSFXPolicy{"default": {Mode: "fixed", AssetID: "cue"}},
		RandomSFXOnImageOverlay:  true,
		RandomSFXOnPhraseOverlay: true,
	}}
	intents, err := OverlaySFXIntentsForPlan(req, plan, []string{"cue"})
	if err != nil {
		t.Fatal(err)
	}
	if len(intents) != 0 {
		t.Fatalf("global off must emit zero overlay cues, got %+v", intents)
	}
}

func TestOverlaySFXCollisionsUseFrameClockAndCooldown(t *testing.T) {
	candidates := []overlaySFXCandidate{
		{intent: scriptpkg.SoundEffectIntent{AssetID: "first", AtMS: 1_000, DurationMS: 300}, priority: overlaySFXGroupPriority(string(scriptpkg.SFXGroupImages)), generated: true},
		{intent: scriptpkg.SoundEffectIntent{AssetID: "second", AtMS: 1_010, DurationMS: 300}, priority: overlaySFXGroupPriority(string(scriptpkg.SFXGroupPhrases)), generated: true},
		{intent: scriptpkg.SoundEffectIntent{AssetID: "third", AtMS: 3_000, DurationMS: 300}, priority: overlaySFXGroupPriority(string(scriptpkg.SFXGroupPhrases)), generated: true},
	}
	kept, err := collapseSimultaneousOverlaySFXCues(candidates, 24, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(kept) != 2 {
		t.Fatalf("1000/1010 ms are frame 24: one generated cue must lose, got %+v", kept)
	}
	if kept[0].AssetID != "first" || kept[1].AssetID != "third" {
		t.Fatalf("the visible group must win the frame: %+v", kept)
	}
}

func TestOverlaySFXExplicitCuesFailOnCollision(t *testing.T) {
	candidates := []overlaySFXCandidate{
		{intent: scriptpkg.SoundEffectIntent{AssetID: "fixed", AtMS: 1_000, DurationMS: 300}, priority: 0},
		{intent: scriptpkg.SoundEffectIntent{AssetID: "transition", AtMS: 1_010, DurationMS: 300}, priority: 0},
	}
	if kept, err := collapseSimultaneousOverlaySFXCues(candidates, 24, 1); err == nil || len(kept) != 0 {
		t.Fatalf("conflicting caller intents must fail instead of silently stacking: kept=%+v err=%v", kept, err)
	}
}

func TestOverlaySFXExplicitCueWinsOverGeneratedCollision(t *testing.T) {
	candidates := []overlaySFXCandidate{
		{intent: scriptpkg.SoundEffectIntent{AssetID: "generated", AtMS: 1_000, DurationMS: 300}, generated: true},
		{intent: scriptpkg.SoundEffectIntent{AssetID: "explicit", AtMS: 1_010, DurationMS: 300}},
	}
	kept, err := collapseSimultaneousOverlaySFXCues(candidates, 24, 1)
	if err != nil || len(kept) != 1 || kept[0].AssetID != "explicit" {
		t.Fatalf("explicit cue must own its frame window: kept=%+v err=%v", kept, err)
	}
}
