package audio

import (
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func cf04Windows() []ClipStartWindow {
	return []ClipStartWindow{
		{SceneID: "intro", PlacementIndex: 0, AssetID: "clip-a", StartUS: 0, EndUS: 200_000},
		{SceneID: "intro", PlacementIndex: 1, AssetID: "clip-b", StartUS: 200_000, EndUS: 3_000_000},
		{SceneID: "freeze", PlacementIndex: 1, AssetID: "clip-c", StartUS: 3_000_000, EndUS: 4_000_000, Freeze: true},
	}
}

func TestCF04SFXUsesOnlyCertifiedIdsAndAdaptiveDuration(t *testing.T) {
	cfg := &scriptpkg.ClipEffectsConfig{
		Seed: "cf04", SFX: &scriptpkg.ClipEffectPolicy{
			Enabled: true, Mode: "fixed", AssetIDs: []string{"whoosh1", "unknown"}, DurationMS: func() *int64 { v := int64(700); return &v }(),
		},
	}
	intents, err := ClipEffectsSFXIntents(cf04Windows(), cfg, []string{"whoosh1", "whoosh2"}, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(intents) != 2 {
		t.Fatalf("intents=%+v, want two real cuts", intents)
	}
	for _, intent := range intents {
		if intent.AssetID != "whoosh1" {
			t.Fatalf("cue escaped the certified pool: %+v", intent)
		}
	}
	// First cut is 200ms long: the cue must not cross the next cut.
	if intents[0].DurationMS != 200 {
		t.Fatalf("adaptive duration = %dms, want 200ms", intents[0].DurationMS)
	}
	if intents[1].DurationMS != 700 {
		t.Fatalf("second duration = %dms, want 700ms", intents[1].DurationMS)
	}
	// A pool with none of the requested ids fails closed.
	if _, err := ClipEffectsSFXIntents(cf04Windows(), cfg, []string{"whoosh2"}, nil); err == nil {
		t.Fatal("empty intersection accepted")
	}
}

func TestCF04PerOccurrenceOverrideCanDisableOneChannel(t *testing.T) {
	cfg := &scriptpkg.ClipEffectsConfig{
		Seed: "cf04", SFX: &scriptpkg.ClipEffectPolicy{Enabled: true, Mode: "fixed", AssetIDs: []string{"whoosh1"}},
		Overrides: []scriptpkg.ClipEffectOverride{{
			SceneID: "intro", PlacementIndex: 1, SFX: &scriptpkg.ClipEffectPolicy{Enabled: false},
		}},
	}
	intents, err := ClipEffectsSFXIntents(cf04Windows(), cfg, []string{"whoosh1"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(intents) != 1 || intents[0].AtMS != 0 {
		t.Fatalf("override failed: %+v", intents)
	}
}

func TestCF05ClipEffectsFadeOutDefaultAndOverride(t *testing.T) {
	cfg := &scriptpkg.ClipEffectsConfig{
		Seed: "cf05",
		SFX:  &scriptpkg.ClipEffectPolicy{Enabled: true, Mode: "fixed", AssetIDs: []string{"whoosh1"}, DurationMS: func() *int64 { v := int64(300); return &v }()},
	}
	intents, err := ClipEffectsSFXIntents(cf04Windows(), cfg, []string{"whoosh1"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(intents) == 0 || intents[0].FadeOutMS != scriptpkg.DefaultClipEffectSFXFadeOutMS {
		t.Fatalf("default fade missing: %+v", intents)
	}
	short := intents[0].FadeOutMS
	if short > intents[0].DurationMS/3 {
		t.Fatalf("fade %dms swallows cue %dms", short, intents[0].DurationMS)
	}
	off := func() *int64 { v := int64(0); return &v }()
	cfg.SFX.FadeOutMS = off
	intents, err = ClipEffectsSFXIntents(cf04Windows(), cfg, []string{"whoosh1"}, nil)
	if err != nil || len(intents) == 0 || intents[0].FadeOutMS != 0 {
		t.Fatalf("explicit fade_out_ms=0 not honored: %+v err=%v", intents, err)
	}
}

func TestCF04SkipsSilentLeadInOfCatalogTransition(t *testing.T) {
	cfg := &scriptpkg.ClipEffectsConfig{
		Seed: "lead-in",
		SFX: &scriptpkg.ClipEffectPolicy{
			Enabled: true, Mode: "fixed",
			AssetIDs:   []string{"1xRxE2yFpKu75dJeFC5L3ENLcaX0LzziI"},
			DurationMS: func() *int64 { v := int64(132); return &v }(),
		},
	}
	intents, err := ClipEffectsSFXIntents(cf04Windows(), cfg, []string{"1xRxE2yFpKu75dJeFC5L3ENLcaX0LzziI"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(intents) == 0 {
		t.Fatal("no intent")
	}
	if intents[0].SourceInMS != 90 {
		t.Fatalf("source_in = %dms, want 90ms to skip the transition's silent lead-in", intents[0].SourceInMS)
	}
}

func TestCF04ClampsWindowWhenCatalogLeadInIsSkipped(t *testing.T) {
	cfg := &scriptpkg.ClipEffectsConfig{
		Seed: "lead-in-clamp",
		SFX: &scriptpkg.ClipEffectPolicy{
			Enabled: true, Mode: "fixed",
			AssetIDs:   []string{"1RS6CdQxuSnsSZZW8dbkqHSEvlAcN-WZe"},
			DurationMS: func() *int64 { v := int64(405); return &v }(),
		},
	}
	windows := []ClipStartWindow{{SceneID: "long", AssetID: "clip-a", StartUS: 0, EndUS: 3_000_000}}
	intents, err := ClipEffectsSFXIntents(windows, cfg, []string{"1RS6CdQxuSnsSZZW8dbkqHSEvlAcN-WZe"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(intents) == 0 {
		t.Fatal("no intent")
	}
	if intents[0].SourceInMS != 40 || intents[0].DurationMS != 343 {
		t.Fatalf("window = source_in %dms duration %dms, want 40/343 for the 383ms impact", intents[0].SourceInMS, intents[0].DurationMS)
	}
}
