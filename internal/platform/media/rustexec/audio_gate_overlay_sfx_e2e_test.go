// Package rustexec — audio_gate_overlay_sfx_e2e_test.go is listen gate C:
// an image-bound overlay SFX projected by the overlay plan must be AUDIBLE in
// the certified final_audio.m4a, at the canonical level and at its real
// length. Gate B proved explicit audio.sound_effects cues reach the master;
// this gate proves the overlay lane does too.
//
// Two defects were invisible at the plan level. The runner sealed the cue
// AFTER the render (fixed in runner_phase_audio.go), and the default was
// -18 dB / 250 ms (fixed in sfx_projection.go), which truncated the indexed
// whoosh files to their attack and buried them under the voiceover. A plan
// assertion could never have caught either: only a rendered band measurement
// can. The stem mix normalizes the summed stems, so the gate certifies the
// default against the canonical render instead of an absolute level.
package rustexec

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/audio"
	capmodel "github.com/Marcuss-ops/PipelineGen/internal/capabilities/overlays/model"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	overlayproject "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/overlayproject"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// overlaySFXGatePlan is one image overlay visible for 1.2s starting at 2s, so
// the 900ms default cue fits its window unclamped and its post-250ms tail can
// be measured inside it.
func overlaySFXGatePlan() *capmodel.OverlayPlan {
	plan := &capmodel.OverlayPlan{
		SchemaVersion: capmodel.SchemaVersionPlan, PlanID: "gate-overlay-sfx", VideoID: "video",
		Width: 1920, Height: 1080, FPSNum: 24, FPSDen: 1,
		Items: []capmodel.OverlayItem{{
			ID: "scene-c:img:1", SceneID: "scene_c", Kind: "image", TemplateID: "image_popup",
			StartMs: 2_000, EndMs: 3_200,
			AssetRefs: []capmodel.OverlayAssetRef{{
				AssetID: "img-c", SHA256: strings.Repeat("e", 64), URL: "assets/c.png",
			}},
		}},
	}
	if err := plan.Validate(); err != nil {
		panic(err)
	}
	return plan
}

// overlaySFXGateTimeline is 8s whose narration ends at 1.5s: the cue at 2s is
// therefore measured in a speech-silent window, where the master limiter
// cannot mask it behind a full-scale voiceover tone.
func overlaySFXGateTimeline(voDurationUS int64) audio.CanonicalTimeline {
	return audio.CanonicalTimeline{
		Version:    audio.TimelineVersion,
		DurationUS: 8_000_000,
		Segments: []audio.TimelineSegment{{
			ID: "scene_c", Index: 0, TimelineStartUS: 0, DurationUS: 8_000_000,
			AudioIntents: []audio.AudioIntent{{
				Mode:               audio.AudioVoiceover,
				VoiceoverAssetID:   "vo-c",
				SourceDurationUS:   voDurationUS,
				TimelineOffsetUS:   0,
				TimelineDurationUS: 1_500_000,
			}},
		}},
	}
}

// TestListenGateOverlaySFXAudibleOnMaster certifies the whole overlay lane:
// projection → layers → sealed master → rendered .m4a → measured band energy.
func TestListenGateOverlaySFXAudibleOnMaster(t *testing.T) {
	musclesPath := resolveMusclesBinary()
	if musclesPath == "" {
		t.Skip("pipelinegen-muscles release binary not installed; run make rust-fetch")
	}
	ffmpegPath := resolveFFmpegBinary()
	if ffmpegPath == "" {
		t.Skip("ffmpeg binary not found")
	}
	ffprobePath := resolveFFprobeBinary(ffmpegPath)

	assetsDir := t.TempDir()
	voPath := filepath.Join(assetsDir, "vo_c.wav")
	generateToneAsset(t, ffmpegPath, voPath, 1000, 2.5)
	// 2s of 3kHz: longer than the 900ms default, so the tail window proves
	// the cue was not truncated to the old 250ms.
	cuePath := filepath.Join(assetsDir, "cue_c.wav")
	generateToneAsset(t, ffmpegPath, cuePath, 3000, 2)
	voDur := probeDurationUS(t, ffprobePath, voPath)
	cueDur := probeDurationUS(t, ffprobePath, cuePath)

	timeline := overlaySFXGateTimeline(voDur)
	if err := timeline.Validate(); err != nil {
		t.Fatalf("gate C canonical timeline is invalid: %v", err)
	}
	renderAssets := audio.ResolvedAudioAssets{
		{AssetID: "vo-c", Path: voPath, DurationUS: voDur},
		{AssetID: "cue-c", Path: cuePath, DurationUS: cueDur},
	}

	project := func(req contract.GenerateRequest) scriptpkg.SoundEffectIntent {
		t.Helper()
		intents, err := overlayproject.OverlaySFXIntentsForPlan(req, overlaySFXGatePlan(), []string{"cue-c"})
		if err != nil {
			t.Fatalf("project overlay SFX: %v", err)
		}
		if len(intents) != 1 {
			t.Fatalf("overlay cues = %+v, want one cue for the one image item", intents)
		}
		return intents[0]
	}
	pinned := func(gainDB, durationMS float64) contract.GenerateRequest {
		duration := int64(durationMS)
		policy := scriptpkg.GroupSFXPolicy{Mode: "fixed", AssetID: "cue-c", GainDB: &gainDB, DurationMS: &duration}
		return contract.GenerateRequest{AudioConfig: contract.AudioConfig{
			OverlayGroupSFX: map[string]scriptpkg.GroupSFXPolicy{"default": policy},
		}}
	}

	// The defaults ARE the acceptance criterion: canonical -10dB and the real
	// cue length, never -18dB and never the 250ms truncation.
	defaults := project(contract.GenerateRequest{AudioConfig: contract.AudioConfig{RandomSFXOnImageOverlay: true}})
	if defaults.AssetID != "cue-c" || defaults.AtMS != 2_000 || defaults.GainDB != -10 || defaults.DurationMS != 900 {
		t.Fatalf("default overlay cue = %+v, want cue-c at 2000ms, 900ms, -10dB", defaults)
	}

	render := func(label string, cue scriptpkg.SoundEffectIntent) gateRender {
		t.Helper()
		started := time.Now()
		plan, err := audio.Compile(timeline, audio.DefaultAudioProfile())
		if err != nil {
			t.Fatalf("compile %s base plan: %v", label, err)
		}
		if err := plan.AppendSFXLayers(timeline, []audio.AudioLayer{{
			AssetID:         cue.AssetID,
			TimelineStartUS: cue.AtMS * 1000,
			DurationUS:      cue.DurationMS * 1000,
			GainDB:          cue.GainDB,
		}}); err != nil {
			t.Fatalf("append %s overlay cue: %v", label, err)
		}
		compileMS := time.Since(started).Milliseconds()
		sfx := trackEvents(plan, audio.TrackSFX)
		if len(sfx) != 1 || sfx[0].AssetID != "cue-c" {
			t.Fatalf("%s sfx track = %+v, want the sealed overlay cue", label, sfx)
		}
		if sfx[0].GainDB != cue.GainDB || sfx[0].DurationUS != cue.DurationMS*1000 {
			t.Fatalf("%s cue = %+v, want the projected gain and length", label, sfx[0])
		}
		master := renderGateAudio(t, musclesPath, ffmpegPath, plan, renderAssets, label)
		certifyGateMaster(t, ffprobePath, master.Path, 8_000_000)
		logGateTiming(t, label, compileMS, master)
		return master
	}

	heard := render("C_overlay_sfx", defaults)
	// The same plan pinned to the canonical level must render identically:
	// the default IS the canonical level, not a quieter second policy.
	canonical := project(pinned(-10, 900))
	if canonical != defaults {
		t.Fatalf("default cue %+v differs from the canonical %+v", defaults, canonical)
	}
	// The old defaults, for the regression: -18dB and 250ms.
	legacyQuiet := project(pinned(-18, 900))
	legacyShort := project(pinned(-10, 250))

	quiet := render("C_overlay_sfx_legacy_minus_18", legacyQuiet)
	short := render("C_overlay_sfx_legacy_250ms", legacyShort)

	// 1. AUDIBLE in the master at its default: the -18dB default sat at the
	//    band noise floor of the mix, which is what "not heard" looked like.
	present := bandMaxVolumeDB(t, ffmpegPath, heard.Path, 1.9, 2.5, 2700, 3300)
	if present <= -20 {
		t.Fatalf("overlay cue peak = %.2f dB in [1.9,2.5), want it audible in the master", present)
	}
	// 2. The -18dB default really was quieter in the same fixture, so the
	//    default change is what made the cue audible.
	quietPeak := bandMaxVolumeDB(t, ffmpegPath, quiet.Path, 1.9, 2.5, 2700, 3300)
	if louder := present - quietPeak; louder < 4 {
		t.Fatalf("default cue is only %.2f dB above the -18dB reference; the old default was inaudible", louder)
	}
	// 3. Longer than the old 250ms truncation: 0.55s after the cue started
	//    a 250ms cue is silent, the default cue is not. The render tail
	//    (limiter/AAC) ends the short cue at ~2.5s, hence the window.
	tail := bandMaxVolumeDB(t, ffmpegPath, heard.Path, 2.55, 2.8, 2700, 3300)
	if tail <= -28 {
		t.Fatalf("overlay cue tail = %.2f dB at [2.55,2.8), want the cue still sounding well past 250ms", tail)
	}
	if shortTail := bandMaxVolumeDB(t, ffmpegPath, short.Path, 2.55, 2.8, 2700, 3300); shortTail >= -45 {
		t.Fatalf("the 250ms cue is still audible at [2.55,2.8) (%.2f dB); the fixture cannot prove the truncation", shortTail)
	}
	// 4. Absent after it ends: the cue plays only inside its own window,
	//    not smeared across the whole timeline. (Before 2s the narration
	//    leaks into the band through the passband edges, so the clean
	//    absence window is the silent tail after the cue.)
	if after := bandMeanVolumeDB(t, ffmpegPath, heard.Path, 3.3, 4.5, 2700, 3300); after >= -45 {
		t.Fatalf("overlay cue band after 3.3s = %.2f dB, want silence", after)
	}
}
