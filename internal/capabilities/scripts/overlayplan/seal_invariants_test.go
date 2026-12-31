package overlayplan

import (
	"strings"
	"testing"

	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
)

func TestValidateSealedOverlayInvariantsRejectsFinalOverlap(t *testing.T) {
	plan := &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{
		{ID: "costanzo", SceneID: "scene-1", Kind: "entity_image", StartMs: 8_000, EndMs: 10_500, StartUS: 8_000_000, DurationUS: 2_500_000},
		{ID: "maria", SceneID: "scene-1", Kind: "entity_image", StartMs: 8_000, EndMs: 10_500, StartUS: 8_000_000, DurationUS: 2_500_000},
	}}
	resolved := []contract.ResolvedScene{{ID: "scene-1", TimelineStartUS: 0, DurationUS: 20_000_000}}
	err := validateSealedOverlayInvariants(plan, resolved)
	if err == nil {
		t.Fatal("the final plan must fail closed on overlapping primary leaves")
	}
	if !strings.Contains(err.Error(), "costanzo") || !strings.Contains(err.Error(), "maria") {
		t.Fatalf("error must name both visual ids: %v", err)
	}
}

func TestValidateSealedOverlayInvariantsAcceptsDisjointLeaves(t *testing.T) {
	plan := &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{
		{ID: "costanzo", SceneID: "scene-1", Kind: "entity_image", StartMs: 8_000, EndMs: 10_500, StartUS: 8_000_000, DurationUS: 2_500_000},
		{ID: "maria", SceneID: "scene-1", Kind: "entity_image", StartMs: 10_500, EndMs: 13_000, StartUS: 10_500_000, DurationUS: 2_500_000},
	}}
	resolved := []contract.ResolvedScene{{ID: "scene-1", TimelineStartUS: 0, DurationUS: 20_000_000}}
	if err := validateSealedOverlayInvariants(plan, resolved); err != nil {
		t.Fatalf("disjoint half-open windows must pass: %v", err)
	}
}

func TestValidateSealedOverlayInvariantsRejectsUnownedScene(t *testing.T) {
	plan := &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{{
		ID: "orphan", SceneID: "missing-scene", Kind: "image", StartMs: 0, EndMs: 1_000,
	}}}
	err := validateSealedOverlayInvariants(plan, []contract.ResolvedScene{{
		ID: "scene-1", TimelineStartUS: 0, DurationUS: 5_000_000,
	}})
	if err == nil || !strings.Contains(err.Error(), "unknown or untimed scene") {
		t.Fatalf("an overlay must resolve to a timed owning scene: %v", err)
	}
}

func TestValidateSealedOverlayInvariantsFindsNestedOverlap(t *testing.T) {
	plan := &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{
		{ID: "long-owner", SceneID: "scene-1", GroupID: "intentional", Kind: "image", StartMs: 0, EndMs: 10_000},
		{ID: "middle", SceneID: "scene-1", GroupID: "intentional", Kind: "image", StartMs: 1_000, EndMs: 2_000},
		{ID: "late-child", SceneID: "scene-1", Kind: "image", StartMs: 3_000, EndMs: 4_000},
	}}
	resolved := []contract.ResolvedScene{{ID: "scene-1", TimelineStartUS: 0, DurationUS: 20_000_000}}
	err := validateSealedOverlayInvariants(plan, resolved)
	if err == nil || !strings.Contains(err.Error(), "long-owner") || !strings.Contains(err.Error(), "late-child") {
		t.Fatalf("nested intervals must compare against every active owner: %v", err)
	}
}

func TestValidateSealedOverlayInvariantsUsesCanonicalFrameGrid(t *testing.T) {
	plan := &capmodel.OverlayPlan{
		FPSNum: 24, FPSDen: 1,
		Items: []capmodel.OverlayItem{
			{ID: "first", SceneID: "scene-1", Kind: "image", StartMs: 1_000, EndMs: 1_200},
			{ID: "second", SceneID: "scene-1", Kind: "image", StartMs: 1_010, EndMs: 1_300},
		},
	}
	resolved := []contract.ResolvedScene{{ID: "scene-1", TimelineStartUS: 0, DurationUS: 5_000_000}}
	if err := validateSealedOverlayInvariants(plan, resolved); err == nil || !strings.Contains(err.Error(), "first") {
		t.Fatalf("leaves 10 ms apart are the same frame at 24 fps: %v", err)
	}
}

func TestValidateSealedOverlayInvariantsAcceptsAdjacentRoundedFrameWindows(t *testing.T) {
	plan := &capmodel.OverlayPlan{FPSNum: 24, FPSDen: 1, Items: []capmodel.OverlayItem{
		{ID: "first-date", SceneID: "scene-1", Kind: "number", TemplateID: "TIMELINE_DATE_CARD", StartMs: 1_000, EndMs: 3_001},
		{ID: "second-date", SceneID: "scene-1", Kind: "number", TemplateID: "TIMELINE_DATE_CARD", StartMs: 3_001, EndMs: 5_001},
	}}
	resolved := []contract.ResolvedScene{{ID: "scene-1", TimelineStartUS: 0, DurationUS: 6_000_000}}
	if err := validateSealedOverlayInvariants(plan, resolved); err != nil {
		t.Fatalf("adjacent exclusive windows sharing only their rounded millisecond edge must pass: %v", err)
	}
}

func TestValidateSealedOverlayInvariantsChecksChainLeaves(t *testing.T) {
	plan := &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{
		{
			ID: "phrase-chain", SceneID: "scene-1", Kind: capmodel.KindPhraseChain,
			StartMs: 0, EndMs: 2_000, StartUS: 0, DurationUS: 2_000_000,
			ChainSegments: []capmodel.ChainSegment{{Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE", StartUS: 0, DurationUS: 2_000_000}},
		},
		{ID: "map-caption", SceneID: "scene-1", Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE", StartMs: 1_500, EndMs: 2_500, StartUS: 1_500_000, DurationUS: 1_000_000},
	}}
	resolved := []contract.ResolvedScene{{ID: "scene-1", TimelineStartUS: 0, DurationUS: 5_000_000}}
	err := validateSealedOverlayInvariants(plan, resolved)
	if err == nil || !strings.Contains(err.Error(), "phrase-chain/segment-0") || !strings.Contains(err.Error(), "map-caption") {
		t.Fatalf("chain leaf overlap must fail closed with both ids: %v", err)
	}
}

func TestValidateSealedOverlayInvariantsAllowsIntentionalOverlapWithinOneChain(t *testing.T) {
	plan := &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{{
		ID: "cumulative-phrases", SceneID: "scene-1", Kind: capmodel.KindPhraseChain,
		StartMs: 159_335, EndMs: 162_507, StartUS: 159_335_000, DurationUS: 3_172_000,
		ChainSegments: []capmodel.ChainSegment{
			{Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE", StartUS: 159_335_000, DurationUS: 3_172_000},
			{Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE", StartUS: 160_688_000, DurationUS: 1_353_000},
		},
	}}}
	resolved := []contract.ResolvedScene{{ID: "scene-1", TimelineStartUS: 0, DurationUS: 200_000_000}}
	if err := validateSealedOverlayInvariants(plan, resolved); err != nil {
		t.Fatalf("overlap owned by one cumulative chain must pass: %v", err)
	}
}

func TestValidateSealedOverlayInvariantsRejectsShortChainPhrase(t *testing.T) {
	plan := &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{{
		ID: "phrase-chain", SceneID: "scene-1", Kind: capmodel.KindPhraseChain,
		StartMs: 0, EndMs: 500, StartUS: 0, DurationUS: 500_000,
		ChainSegments: []capmodel.ChainSegment{{Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE", StartUS: 0, DurationUS: 500_000}},
	}}}
	err := validateSealedOverlayInvariants(plan, []contract.ResolvedScene{{ID: "scene-1", TimelineStartUS: 0, DurationUS: 5_000_000}})
	if err == nil || !strings.Contains(err.Error(), "phrase segment") {
		t.Fatalf("short chain phrase must fail closed: %v", err)
	}
}

func TestValidateSealedOverlayInvariantsRejectsSceneEscapeAndShortPhrase(t *testing.T) {
	resolved := []contract.ResolvedScene{{ID: "scene-1", TimelineStartUS: 2_000_000, DurationUS: 5_000_000}}
	escaped := &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{
		{ID: "late", SceneID: "scene-1", Kind: "image", StartMs: 7_000, EndMs: 8_000, StartUS: 7_000_000, DurationUS: 1_000_000},
	}}
	if err := validateSealedOverlayInvariants(escaped, resolved); err == nil || !strings.Contains(err.Error(), "escapes scene") {
		t.Fatalf("scene escape must fail closed: %v", err)
	}
	short := &capmodel.OverlayPlan{Items: []capmodel.OverlayItem{
		{ID: "short", SceneID: "scene-1", Kind: "text_phrase", TemplateID: "IMPORTANT_PHRASE", StartMs: 2_000, EndMs: 2_096, StartUS: 2_000_000, DurationUS: 96_000},
	}}
	if err := validateSealedOverlayInvariants(short, resolved); err == nil || !strings.Contains(err.Error(), "readable hold") {
		t.Fatalf("short phrase must fail closed after the final floor: %v", err)
	}
}
