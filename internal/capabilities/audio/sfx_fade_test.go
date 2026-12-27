package audio

import "testing"

func TestSFXFadeOutEmitsCanonicalAutomation(t *testing.T) {
	plan, err := CompileWithLayers(combinedTimeline(), DefaultAudioProfile(), nil,
		[]AudioLayer{{AssetID: "sfx-whoosh", TimelineStartUS: 500_000, DurationUS: 100_000, FadeOutUS: 80_000}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var fade *AudioAutomation
	for i := range plan.Automation {
		if plan.Automation[i].TargetTrackID == "sfx" {
			fade = &plan.Automation[i]
		}
	}
	if fade == nil {
		t.Fatalf("no SFX fade automation in %+v", plan.Automation)
	}
	if fade.StartUS != 500_000 || fade.EndUS != 600_000 {
		t.Fatalf("fade window = [%d,%d], want [500000,600000]", fade.StartUS, fade.EndUS)
	}
	if fade.ReleaseUS != 50_000 {
		t.Fatalf("release = %dus, want 50000us (clamped to half the cue)", fade.ReleaseUS)
	}
	if fade.AttackUS <= 0 || fade.AttackUS > 5_000 {
		t.Fatalf("attack = %dus, want a short click-free ramp", fade.AttackUS)
	}
}

func TestSFXWithoutFadeKeepsHardStop(t *testing.T) {
	plan, err := CompileWithLayers(combinedTimeline(), DefaultAudioProfile(), nil,
		[]AudioLayer{{AssetID: "impact", TimelineStartUS: 500_000, DurationUS: 100_000}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range plan.Automation {
		if a.TargetTrackID == "sfx" {
			t.Fatalf("unexpected fade on legacy SFX: %+v", a)
		}
	}
}
