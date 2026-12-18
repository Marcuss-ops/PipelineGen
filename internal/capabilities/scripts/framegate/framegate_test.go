package framegate

import (
	"fmt"
	"testing"
)

func cert(asset string, fps FPS, frames int64, keyframes []int64, closed bool) MediaCertificate {
	return MediaCertificate{
		AssetID: asset, SHA256: "sha-" + asset, FPS: fps,
		FrameCount: frames, DurationMS: fps.DurationMS(frames),
		Keyframes: keyframes, ClosedGOP: closed,
	}
}

func TestWindow243Vs244FramesRejectedWithDelta(t *testing.T) {
	// 24 fps source certified at 243 frames (~10125ms); request 244 frames.
	c := cert("clip-a", FPS{24, 1}, 243, []int64{0}, true)
	plan := Plan{Revision: "rev-1", Placements: []Placement{{
		SceneID: "scene-90", ClipID: "clip-a", SourceInMS: 0, SourceOutMS: 10167, Resolved: true,
	}}}
	rep := Gate2(plan, map[string]MediaCertificate{"clip-a": c})
	if rep.Valid {
		t.Fatal("window needing 244 frames on a 243-frame source must be rejected")
	}
	if len(rep.Violations) != 1 {
		t.Fatalf("violations = %+v, want 1", rep.Violations)
	}
	v := rep.Violations[0]
	if v.Code != "window_past_source" || v.RequestedFrames != 244 || v.CertifiedFrames != 243 || v.DeltaFrames != 1 {
		t.Fatalf("violation = %+v, want window_past_source 244/243 delta=1", v)
	}
	if v.HTTPStatus != 422 || v.Retryable {
		t.Fatalf("violation status/retryable = %d/%v, want deterministic 422", v.HTTPStatus, v.Retryable)
	}
	if rep.Receipt != nil {
		t.Fatal("rejected plan must not emit a receipt")
	}
}

func TestWindow256Vs257FramesRejected(t *testing.T) {
	// 25 fps source: 256 frames = 10240ms, request 257 frames = 10280ms.
	c := cert("clip-b", FPS{25, 1}, 256, []int64{0}, true)
	plan := Plan{Revision: "rev-1", Placements: []Placement{{
		SceneID: "scene-1", ClipID: "clip-b", SourceInMS: 0, SourceOutMS: 10280, Resolved: true,
	}}}
	rep := Gate2(plan, map[string]MediaCertificate{"clip-b": c})
	if rep.Valid || len(rep.Violations) != 1 || rep.Violations[0].DeltaFrames != 1 {
		t.Fatalf("report = %+v, want 1-frame overflow", rep)
	}
}

func TestGate1DefersTTSGate2ResolvesAndRejectsLongerDuration(t *testing.T) {
	c := cert("clip-a", FPS{24, 1}, 240, []int64{0}, true)
	base := Placement{SceneID: "s1", ClipID: "clip-a", SourceInMS: 0, SourceOutMS: 5000, TTSDependent: true, Resolved: false}
	plan := Plan{Revision: "rev-1", Placements: []Placement{base}}
	g1 := Gate1(plan, map[string]MediaCertificate{"clip-a": c})
	if !g1.Valid || !g1.Deferred || !g1.NeedGate2 || len(g1.Violations) != 0 {
		t.Fatalf("gate1 = %+v, want valid deferred needing gate2", g1)
	}
	// Gate 2 with unresolved TTS must refuse instead of guessing.
	g2 := Gate2(plan, map[string]MediaCertificate{"clip-a": c})
	if g2.Valid || len(g2.Violations) != 1 || g2.Violations[0].Code != "unresolved_tts_window" {
		t.Fatalf("gate2 unresolved = %+v, want unresolved_tts_window", g2)
	}
	// Longer TTS resolves the window past the 240-frame source (10s = 240 frames).
	longer := plan
	longer.Placements = []Placement{{SceneID: "s1", ClipID: "clip-a", SourceInMS: 0, SourceOutMS: 11000, DurationMS: 11000, TTSDependent: true, Resolved: true}}
	g2 = Gate2(longer, map[string]MediaCertificate{"clip-a": c})
	if g2.Valid || len(g2.Violations) != 1 || g2.Violations[0].Code != "window_past_source" {
		t.Fatalf("gate2 longer TTS = %+v, want window_past_source", g2)
	}
}

func TestRationalFPSAndUnalignedMilliseconds(t *testing.T) {
	fps := FPS{30000, 1001}
	// 1001ms at 29.97fps = 29.97 frames -> round-half-up 30.
	if got := fps.FrameAtMS(1001); got != 30 {
		t.Fatalf("FrameAtMS(1001) = %d, want 30", got)
	}
	// 1000ms = 29.970 -> 30; half-open window [0,1000) consumes 30 frames.
	c := cert("clip-ntsc", fps, 300, []int64{0}, true)
	plan := Plan{Revision: "r", Placements: []Placement{{
		SceneID: "s", ClipID: "clip-ntsc", SourceInMS: 0, SourceOutMS: 1001, Resolved: true,
	}}}
	rep := Gate2(plan, map[string]MediaCertificate{"clip-ntsc": c})
	if !rep.Valid || rep.Receipt == nil || rep.Receipt.Scenes[0].RequestedFrames != 30 {
		t.Fatalf("report = %+v, want valid 30 frames at 30000/1001", rep)
	}
}

func TestCopyLaneRequiresClosedGOPAndKeyframeStart(t *testing.T) {
	c := cert("clip-c", FPS{24, 1}, 240, []int64{0, 48, 96}, false)
	plan := Plan{Revision: "r", Placements: []Placement{{
		SceneID: "s", ClipID: "clip-c", SourceInMS: 3000, SourceOutMS: 5000, Resolved: true, CopyLane: true,
	}}}
	rep := Gate2(plan, map[string]MediaCertificate{"clip-c": c})
	if rep.Valid || len(rep.Violations) != 2 {
		t.Fatalf("violations = %+v, want open-gop + start-not-keyframe", rep.Violations)
	}
	codes := map[string]bool{}
	for _, v := range rep.Violations {
		codes[v.Code] = true
	}
	if !codes["copy_lane_open_gop"] || !codes["copy_lane_start_not_keyframe"] {
		t.Fatalf("codes = %v", codes)
	}
}

func TestGate2CollectsAllViolationsIncludingLastSceneAndReceiptDeterministic(t *testing.T) {
	certs := map[string]MediaCertificate{}
	var placements []Placement
	for i := 1; i <= 90; i++ {
		id := fmt.Sprintf("clip-%02d", i)
		certs[id] = cert(id, FPS{24, 1}, 240, []int64{0}, true)
		placements = append(placements, Placement{
			SceneID: fmt.Sprintf("scene-%02d", i), ClipID: id,
			SourceInMS: 0, SourceOutMS: 5000, Resolved: true,
		})
	}
	plan := Plan{Revision: "rev-90", Policy: "canonical", Placements: placements}
	first := Gate2(plan, certs)
	if !first.Valid || first.Receipt == nil || len(first.Receipt.Scenes) != 90 {
		t.Fatalf("90-scene valid plan rejected: %+v", first.Violations)
	}
	second := Gate2(plan, certs)
	if first.Receipt.PlanSHA256 == "" || first.Receipt.PlanSHA256 != second.Receipt.PlanSHA256 {
		t.Fatalf("plan SHA not deterministic: %q vs %q", first.Receipt.PlanSHA256, second.Receipt.PlanSHA256)
	}
	if err := VerifyReceipt(first.Receipt, plan, certs); err != nil {
		t.Fatalf("verify fresh receipt: %v", err)
	}
	// Last scene invalid + another earlier scene invalid: both reported, zero green.
	bad := plan
	bad.Placements = append([]Placement(nil), plan.Placements...)
	bad.Placements[0].SourceOutMS = 12000
	bad.Placements[89].SourceOutMS = 15000
	rep := Gate2(bad, certs)
	if rep.Valid || len(rep.Violations) != 2 {
		t.Fatalf("violations = %+v, want 2 collected", rep.Violations)
	}
	if rep.Violations[0].SceneID != "scene-01" || rep.Violations[1].SceneID != "scene-90" {
		t.Fatalf("scene order = %s,%s", rep.Violations[0].SceneID, rep.Violations[1].SceneID)
	}
}

func TestVerifyReceiptRejectsStaleCertificateOrSource(t *testing.T) {
	c := cert("clip-a", FPS{24, 1}, 240, []int64{0}, true)
	plan := Plan{Revision: "rev-1", Placements: []Placement{{
		SceneID: "s", ClipID: "clip-a", SourceInMS: 0, SourceOutMS: 4000, Resolved: true,
	}}}
	certs := map[string]MediaCertificate{"clip-a": c}
	rep := Gate2(plan, certs)
	if !rep.Valid {
		t.Fatalf("unexpected violations: %+v", rep.Violations)
	}
	// Source changed (re-ingested bytes / new SHA) invalidates the receipt.
	changed := certs["clip-a"]
	changed.SHA256 = "sha-clip-a-v2"
	if err := VerifyReceipt(rep.Receipt, plan, map[string]MediaCertificate{"clip-a": changed}); err == nil {
		t.Fatal("stale receipt accepted after source SHA change")
	}
	// Plan revision changed invalidates the receipt.
	plan2 := plan
	plan2.Revision = "rev-2"
	if err := VerifyReceipt(rep.Receipt, plan2, certs); err == nil {
		t.Fatal("stale receipt accepted after plan revision change")
	}
}

func TestBudgetAndMissingAssetViolations(t *testing.T) {
	c := cert("clip-a", FPS{24, 1}, 240, []int64{0}, true)
	plan := Plan{Revision: "r", BudgetMS: 3000, Placements: []Placement{
		{SceneID: "s1", ClipID: "clip-a", SourceInMS: 0, SourceOutMS: 4000, Resolved: true},
		{SceneID: "s2", ClipID: "missing", SourceInMS: 0, SourceOutMS: 4000, Resolved: true},
	}}
	rep := Gate2(plan, map[string]MediaCertificate{"clip-a": c})
	codes := map[string]bool{}
	for _, v := range rep.Violations {
		codes[v.Code] = true
	}
	if !codes["budget_exceeded"] || !codes["missing_asset"] {
		t.Fatalf("codes = %v, want budget_exceeded and missing_asset", codes)
	}
}
