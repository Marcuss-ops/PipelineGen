package script

import "testing"

func TestClipEffectsValidationAndDeterministicSelection(t *testing.T) {
	prob := 1.0
	min, max, dur := int64(100), int64(1000), int64(400)
	cfg := &ClipEffectsConfig{
		Seed: "episode-02-variant-B", IncludeFirst: true,
		SFX: &ClipEffectPolicy{Enabled: true, Mode: "random", Probability: &prob,
			AssetIDs: []string{"whoosh1", "whoosh2"}, MinMS: &min, MaxMS: &max, GainDB: func() *float64 { v := -6.0; return &v }()},
		Transition: &ClipEffectPolicy{Enabled: true, Mode: "random",
			MotionIDs: []string{"lightleak_anamorphic_pass", "lightleak_bokeh_pass"}, MinMS: func() *int64 { v := int64(200); return &v }(), MaxMS: &max},
	}
	if err := ValidateClipEffectsConfig(cfg); err != nil {
		t.Fatalf("valid block rejected: %v", err)
	}
	first, ok := SelectClipEffect(cfg, "sfx", "intro", 0, []string{"whoosh1", "whoosh2"})
	if !ok || first == "" {
		t.Fatal("fixed probability=1 must always select")
	}
	again, _ := SelectClipEffect(cfg, "sfx", "intro", 0, []string{"whoosh1", "whoosh2"})
	if first != again {
		t.Fatalf("retry changed the choice: %s -> %s", first, again)
	}
	// Sound and image seeds are independent.
	soundBefore := first
	visualA, _ := SelectClipEffect(cfg, "transition", "intro", 0, cfg.Transition.MotionIDs)
	cfg.SFX.AssetIDs = []string{"whoosh3", "whoosh4"}
	visualB, _ := SelectClipEffect(cfg, "transition", "intro", 0, cfg.Transition.MotionIDs)
	if visualA != visualB {
		t.Fatalf("changing an SFX changed the light leak: %s -> %s", visualA, visualB)
	}
	if soundBefore == "" {
		t.Fatal("empty selection")
	}
	// Duration stays in bounds and is reproducible.
	if d := cfg.SFX.EffectiveDurationMS(cfg.Seed, "sfx", "intro", 0); d < min || d > max {
		t.Fatalf("duration %d outside [%d,%d]", d, min, max)
	}
	_ = dur
}

func TestClipEffectsValidationFailClosed(t *testing.T) {
	cases := []struct {
		name string
		cfg  *ClipEffectsConfig
	}{
		{"unknown mode", &ClipEffectsConfig{SFX: &ClipEffectPolicy{Enabled: true, Mode: "auto", AssetIDs: []string{"a"}}}},
		{"empty pool", &ClipEffectsConfig{SFX: &ClipEffectPolicy{Enabled: true, Mode: "random"}}},
		{"fixed with many ids", &ClipEffectsConfig{SFX: &ClipEffectPolicy{Enabled: true, Mode: "fixed", AssetIDs: []string{"a", "b"}}}},
		{"duplicate id", &ClipEffectsConfig{SFX: &ClipEffectPolicy{Enabled: true, Mode: "random", AssetIDs: []string{"a", "a"}}}},
		{"sfx too short", &ClipEffectsConfig{SFX: &ClipEffectPolicy{Enabled: true, Mode: "random", AssetIDs: []string{"a"}, MinMS: func() *int64 { v := int64(50); return &v }()}}},
		{"sfx too long", &ClipEffectsConfig{SFX: &ClipEffectPolicy{Enabled: true, Mode: "random", AssetIDs: []string{"a"}, MaxMS: func() *int64 { v := int64(1200); return &v }()}}},
		{"transition too short", &ClipEffectsConfig{Transition: &ClipEffectPolicy{Enabled: true, Mode: "random", MotionIDs: []string{"m"}, DurationMS: func() *int64 { v := int64(100); return &v }()}}},
		{"unsupported type", &ClipEffectsConfig{Transition: &ClipEffectPolicy{Enabled: true, Mode: "random", MotionIDs: []string{"m"}, Types: []string{"glitch"}}}},
		{"motion ids without light leak", &ClipEffectsConfig{Transition: &ClipEffectPolicy{Enabled: true, Mode: "random", MotionIDs: []string{"m"}, Types: []string{"flash"}}}},
		{"transition fixed with two families", &ClipEffectsConfig{Transition: &ClipEffectPolicy{Enabled: true, Mode: "fixed", Types: []string{"flash", "dip_to_black"}}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := ValidateClipEffectsConfig(tc.cfg); err == nil {
				t.Fatal("invalid clip_effects accepted")
			}
		})
	}
}

func TestClipEffectsProbabilityZeroSkipsEveryCut(t *testing.T) {
	zero := 0.0
	cfg := &ClipEffectsConfig{Seed: "s", SFX: &ClipEffectPolicy{Enabled: true, Mode: "random", Probability: &zero, AssetIDs: []string{"a"}}}
	for i := 0; i < 20; i++ {
		if _, ok := SelectClipEffect(cfg, "sfx", "scene", i, []string{"a"}); ok {
			t.Fatalf("probability 0 selected at placement %d", i)
		}
	}
}

func TestClipEffectsTransitionFamiliesValidateAndProject(t *testing.T) {
	cfg := &ClipEffectsConfig{
		Seed: "families",
		Transition: &ClipEffectPolicy{Enabled: true, Mode: "random",
			Types: []string{"light_leak", "flash", "dip_to_black"}},
	}
	if err := ValidateClipEffectsConfig(cfg); err != nil {
		t.Fatalf("valid multi-family transition rejected: %v", err)
	}
	got := cfg.Transition.EffectiveTransitionTypes()
	if len(got) != 3 || got[0] != ClipTransitionLightLeak || got[1] != ClipTransitionFlash || got[2] != ClipTransitionDipToBlack {
		t.Fatalf("EffectiveTransitionTypes = %v", got)
	}
	fixed := &ClipEffectsConfig{Transition: &ClipEffectPolicy{Enabled: true, Mode: "fixed", Types: []string{"flash"}}}
	if err := ValidateClipEffectsConfig(fixed); err != nil {
		t.Fatalf("fixed flash rejected: %v", err)
	}
	if types := (&ClipEffectPolicy{}).EffectiveTransitionTypes(); len(types) != 1 || types[0] != ClipTransitionLightLeak {
		t.Fatalf("default transition family = %v, want light_leak", types)
	}
}
