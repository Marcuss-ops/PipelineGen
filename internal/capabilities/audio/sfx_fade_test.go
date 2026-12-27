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

func TestSFXLayerGainIsPreservedInPlan(t *testing.T) {
	plan, err := CompileWithLayers(combinedTimeline(), DefaultAudioProfile(), nil,
		[]AudioLayer{{AssetID: "sfx-gain", TimelineStartUS: 500_000, DurationUS: 100_000, GainDB: -3}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, track := range plan.Tracks {
		if track.Role != TrackSFX {
			continue
		}
		for _, event := range track.Events {
			if event.AssetID == "sfx-gain" {
				if event.GainDB != -3 {
					t.Fatalf("event gain = %v dB, want -3 dB (payload gain must not be replaced by the policy default)", event.GainDB)
				}
				return
			}
		}
	}
	t.Fatal("compiled plan has no sfx-gain event")
}
