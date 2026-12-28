package audio

import (
	"testing"

	capabilityaudio "github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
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

// RJ-07: the single pure intersection rejects an offset at the segment end,
// rounds a start that reaches the end, and clamps a clip crossing its segment.
func TestRJ07ClipStartIntersectionIsSingleAndBounded(t *testing.T) {
	clip := func(offset, dur int64) capabilityaudio.VideoSegment {
		return capabilityaudio.VideoSegment{AssetID: "clip-a", TimelineOffsetUS: offset, TimelineDurationUS: dur}
	}
	if _, reason := buildClipStartWindow("s", 0, 0, 0, 1_000_000, 5_000_000, clip(1_000_000, 200_000)); reason == "" {
		t.Fatal("offset equal to segment duration was admitted")
	}
	if _, reason := buildClipStartWindow("s", 0, 0, 0, 1_000_000, 5_000_000, clip(999_600, 400)); reason == "" {
		t.Fatal("start rounded to the end was admitted")
	}
	w, reason := buildClipStartWindow("s", 0, 0, 0, 1_000_000, 5_000_000, clip(0, 3_000_000))
	if reason != "" || w.EndUS != 1_000_000 {
		t.Fatalf("crossing clip window = %+v reason=%q, want end clamped to segment", w, reason)
	}
	w, reason = buildClipStartWindow("s", 0, 0, 0, 10_000_000, 2_000_000, clip(0, 4_000_000))
	if reason != "" || w.EndUS != 2_000_000 {
		t.Fatalf("timeline end not clamped: %+v reason=%q", w, reason)
	}
}

// RJ-08: source bounds come from metadata, so a new ID with the same verified
// duration is clamped identically and a fully silent source is excluded.
func TestRJ08SourceMetadataControlsTrim(t *testing.T) {
	const newID = "test-new-short-impact"
	clipEffectSourceMetadata[newID] = clipEffectSourceMeta{SourceDurationMS: 383, AttackSkipMS: 40}
	defer delete(clipEffectSourceMetadata, newID)
	for _, id := range []string{"1RS6CdQxuSnsSZZW8dbkqHSEvlAcN-WZe", newID} {
		cfg := &scriptpkg.ClipEffectsConfig{
			Seed: "rj08",
			SFX:  &scriptpkg.ClipEffectPolicy{Enabled: true, Mode: "fixed", AssetIDs: []string{id}, DurationMS: func() *int64 { v := int64(477); return &v }()},
		}
		cfg.SFX.FadeOutMS = func() *int64 { v := int64(80); return &v }()
		intents, err := ClipEffectsSFXIntents([]ClipStartWindow{{SceneID: "s", AssetID: "clip", StartUS: 0, EndUS: 10_000_000}}, cfg, []string{id}, nil)
		if err != nil || len(intents) != 1 {
			t.Fatalf("%s: intents=%+v err=%v", id, intents, err)
		}
		in := intents[0]
		if in.SourceInMS != 40 || in.DurationMS != 343 {
			t.Fatalf("%s: trim = %d/%d, want 40/343", id, in.SourceInMS, in.DurationMS)
		}
		if in.SourceInMS+in.DurationMS > 383 {
			t.Fatalf("%s: window overruns 383ms source", id)
		}
		if in.FadeOutMS > in.DurationMS {
			t.Fatalf("%s: fade %d exceeds duration %d", id, in.FadeOutMS, in.DurationMS)
		}
	}
	// A window at or below the attack skip leaves no audible material.
	clipEffectSourceMetadata["test-silent"] = clipEffectSourceMeta{SourceDurationMS: 100, AttackSkipMS: 100}
	defer delete(clipEffectSourceMetadata, "test-silent")
	cfg := &scriptpkg.ClipEffectsConfig{Seed: "rj08", SFX: &scriptpkg.ClipEffectPolicy{Enabled: true, Mode: "fixed", AssetIDs: []string{"test-silent"}, DurationMS: func() *int64 { v := int64(100); return &v }()}}
	intents, err := ClipEffectsSFXIntents([]ClipStartWindow{{SceneID: "s", AssetID: "clip", StartUS: 0, EndUS: 10_000_000}}, cfg, []string{"test-silent"}, nil)
	if err != nil || len(intents) != 0 {
		t.Fatalf("silent source was not excluded: intents=%+v err=%v", intents, err)
	}
}
