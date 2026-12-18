package framegate

import (
	"crypto/sha256"
	"fmt"
	"sort"
	"testing"
	"time"
)

func cert(asset string, fps FPS, frames int64, keyframes []int64, closed bool) MediaCertificate {
	return MediaCertificate{
		AssetID: asset, SHA256: testSHA(asset), FPS: fps,
		FrameCount: frames, DurationMS: fps.DurationMS(frames),
		Keyframes: keyframes, ClosedGOP: closed,
	}
}

func testSHA(value string) string { sum := sha256.Sum256([]byte(value)); return fmt.Sprintf("%x", sum) }

func TestGate1CachedP95For90ScenesUnder200ms(t *testing.T) {
	certs := make(map[string]MediaCertificate, 90)
	plan := Plan{Revision: "p95-fixed-revision"}
	for i := 0; i < 90; i++ {
		id, scene := fmt.Sprintf("clip-%02d", i), fmt.Sprintf("scene-%02d", i)
		certs[id] = cert(id, FPS{24, 1}, 24*60, []int64{0}, true)
		plan.Placements = append(plan.Placements, Placement{SceneID: scene, ClipID: id, SourceInMS: 0, SourceOutMS: 10_000, Resolved: true})
	}
	const samples = 500
	latencies := make([]time.Duration, 0, samples)
	for i := 0; i < samples; i++ {
		started := time.Now()
		report := Gate1(plan, certs)
		latencies = append(latencies, time.Since(started))
		if !report.Valid {
			t.Fatalf("cached Gate1 rejected 90-scene plan: %+v", report.Violations)
		}
	}
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	p95 := latencies[(samples*95+99)/100-1]
	t.Logf("cached Gate1 90-scene P95: %s (%d samples)", p95, samples)
	if p95 >= 200*time.Millisecond {
		t.Fatalf("cached Gate1 P95=%s exceeds 200ms", p95)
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

func TestFrameMismatchViolationCarriesFullTuple(t *testing.T) {
	// VeloxEditiingg #47 step 3: the mismatch report must carry artifact
	// identity, frame_count, source_in/out, timebase and the requested frame
	// range, so the refusal is reproducible without re-probing the artifact.
	c := cert("clip-tuple", FPS{24, 1}, 243, []int64{0}, true)
	plan := Plan{Revision: "rev-tuple", Placements: []Placement{{
		SceneID: "scene-9", ClipID: "clip-tuple", SourceInMS: 125, SourceOutMS: 10292, Resolved: true,
	}}}
	rep := Gate2(plan, map[string]MediaCertificate{"clip-tuple": c})
	if rep.Valid || len(rep.Violations) != 1 {
		t.Fatalf("report = %+v, want exactly one violation", rep)
	}
	v := rep.Violations[0]
	if v.SourceSHA256 != testSHA("clip-tuple") {
		t.Fatalf("violation artifact identity = %q, want the certified SHA-256", v.SourceSHA256)
	}
	if v.FPSNum != 24 || v.FPSDen != 1 {
		t.Fatalf("violation timebase = %d/%d, want the certified rational fps", v.FPSNum, v.FPSDen)
	}
	if v.SourceInMS != 125 || v.SourceOutMS <= v.SourceInMS {
		t.Fatalf("violation window = [%d,%d), want the measured half-open source window", v.SourceInMS, v.SourceOutMS)
	}
	if v.RequestedFrames <= 0 || v.CertifiedFrames != 243 {
		t.Fatalf("violation frames = %d/%d, want requested vs certified frame counts", v.RequestedFrames, v.CertifiedFrames)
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
	changed.SHA256 = testSHA("clip-a-v2")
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

func TestInvalidIntervalsAndNegativeStartAreDeterministic422(t *testing.T) {
	c := cert("clip-a", FPS{24, 1}, 240, []int64{0}, true)
	certs := map[string]MediaCertificate{"clip-a": c}
	cases := []struct {
		name string
		p    Placement
	}{
		{"negative-start", Placement{SceneID: "s-neg", ClipID: "clip-a", SourceInMS: -100, SourceOutMS: 1000, Resolved: true}},
		{"non-positive-window", Placement{SceneID: "s-zero", ClipID: "clip-a", SourceInMS: 1000, SourceOutMS: 1000, Resolved: true}},
		{"inverted-window", Placement{SceneID: "s-inv", ClipID: "clip-a", SourceInMS: 2000, SourceOutMS: 1000, Resolved: true}},
	}
	for _, tc := range cases {
		rep := Gate2(Plan{Revision: "rev", Placements: []Placement{tc.p}}, certs)
		if rep.Valid || rep.Receipt != nil {
			t.Fatalf("%s: report = %+v, want rejection without receipt", tc.name, rep)
		}
		if len(rep.Violations) != 1 || rep.Violations[0].Code != "invalid_interval" {
			t.Fatalf("%s: violations = %+v, want one invalid_interval", tc.name, rep.Violations)
		}
		if rep.Violations[0].HTTPStatus != 422 || rep.Violations[0].Retryable {
			t.Fatalf("%s: status/retryable = %d/%v, want deterministic 422", tc.name, rep.Violations[0].HTTPStatus, rep.Violations[0].Retryable)
		}
		if rep.Violations[0].Remediation == "" {
			t.Fatalf("%s: remediation must be actionable", tc.name)
		}
	}
}

func TestWindowMappingToZeroFramesIsRejected(t *testing.T) {
	// 1 fps source: a 400ms window rounds to zero frames.
	c := cert("clip-low", FPS{1, 1}, 10, []int64{0}, true)
	rep := Gate2(Plan{Revision: "rev", Placements: []Placement{{
		SceneID: "s0", ClipID: "clip-low", SourceInMS: 0, SourceOutMS: 400, Resolved: true,
	}}}, map[string]MediaCertificate{"clip-low": c})
	if rep.Valid || len(rep.Violations) != 1 || rep.Violations[0].Code != "invalid_interval" || rep.Violations[0].RequestedFrames != 0 {
		t.Fatalf("report = %+v, want invalid_interval with 0 frames", rep)
	}
}

func TestInvalidCertificateIsRefusedPerScene(t *testing.T) {
	plan := Plan{Revision: "rev", Placements: []Placement{{
		SceneID: "s1", ClipID: "clip-a", SourceInMS: 0, SourceOutMS: 1000, Resolved: true,
	}}}
	broken := []struct {
		name string
		cert MediaCertificate
	}{
		{"missing-sha", MediaCertificate{AssetID: "clip-a", FPS: FPS{24, 1}, FrameCount: 240}},
		{"zero-frames", MediaCertificate{AssetID: "clip-a", SHA256: "sha", FPS: FPS{24, 1}, FrameCount: 0}},
		{"invalid-fps", MediaCertificate{AssetID: "clip-a", SHA256: testSHA("clip-a"), FPS: FPS{0, 1}, FrameCount: 240}},
		{"invalid-sha", MediaCertificate{AssetID: "clip-a", SHA256: "not-a-sha256", FPS: FPS{24, 1}, FrameCount: 240}},
	}
	for _, tc := range broken {
		rep := Gate2(plan, map[string]MediaCertificate{"clip-a": tc.cert})
		if rep.Valid || rep.Receipt != nil || len(rep.Violations) != 1 || rep.Violations[0].Code != "certificate_invalid" {
			t.Fatalf("%s: report = %+v, want certificate_invalid without receipt", tc.name, rep)
		}
	}
}

func TestGate1ValidatesKnownWindowsWithoutEmittingReceipt(t *testing.T) {
	c := cert("clip-a", FPS{24, 1}, 240, []int64{0}, true)
	certs := map[string]MediaCertificate{"clip-a": c}
	okPlan := Plan{Revision: "rev", Placements: []Placement{{
		SceneID: "s1", ClipID: "clip-a", SourceInMS: 0, SourceOutMS: 4000, Resolved: true,
	}}}
	rep := Gate1(okPlan, certs)
	if !rep.Valid || rep.Receipt != nil || rep.NeedGate2 {
		t.Fatalf("gate1 known valid window = %+v, want valid without receipt", rep)
	}
	badPlan := Plan{Revision: "rev", Placements: []Placement{{
		SceneID: "s1", ClipID: "clip-a", SourceInMS: 0, SourceOutMS: 12000, Resolved: true,
	}}}
	rep = Gate1(badPlan, certs)
	if rep.Valid || rep.Receipt != nil || len(rep.Violations) != 1 || rep.Violations[0].Code != "window_past_source" {
		t.Fatalf("gate1 known overflow = %+v, want window_past_source", rep)
	}
}

func TestMissingRevisionAndEmptyPlacementsRefused(t *testing.T) {
	c := cert("clip-a", FPS{24, 1}, 240, []int64{0}, true)
	certs := map[string]MediaCertificate{"clip-a": c}
	rep := Gate1(Plan{Placements: []Placement{{SceneID: "s", ClipID: "clip-a", SourceInMS: 0, SourceOutMS: 1000, Resolved: true}}}, certs)
	if rep.Valid || len(rep.Violations) != 1 || rep.Violations[0].Code != "plan_revision_missing" {
		t.Fatalf("missing revision = %+v", rep)
	}
	rep = Gate1(Plan{Revision: "rev"}, certs)
	if rep.Valid || len(rep.Violations) != 1 || rep.Violations[0].Code != "placements_missing" {
		t.Fatalf("empty placements = %+v", rep)
	}
}

func TestReceiptTamperedScenesOrWrongVersionRejected(t *testing.T) {
	c := cert("clip-a", FPS{24, 1}, 240, []int64{0}, true)
	plan := Plan{Revision: "rev", Placements: []Placement{{
		SceneID: "s1", ClipID: "clip-a", SourceInMS: 0, SourceOutMS: 4000, Resolved: true,
	}}}
	certs := map[string]MediaCertificate{"clip-a": c}
	rep := Gate2(plan, certs)
	if !rep.Valid {
		t.Fatalf("unexpected violations: %+v", rep.Violations)
	}
	// A tampered scene row (end frame widened) must not verify even though the
	// plan digest is untouched.
	tampered := *rep.Receipt
	tampered.Scenes = append([]SceneReceipt(nil), rep.Receipt.Scenes...)
	tampered.Scenes[0].EndFrame++
	if err := VerifyReceipt(&tampered, plan, certs); err == nil {
		t.Fatal("tampered receipt scene table accepted")
	}
	wrongVersion := *rep.Receipt
	wrongVersion.Version = "framegate.receipt.v0"
	if err := VerifyReceipt(&wrongVersion, plan, certs); err == nil {
		t.Fatal("stale receipt version accepted")
	}
	if err := VerifyReceipt(nil, plan, certs); err == nil {
		t.Fatal("nil receipt accepted")
	}
	// Asset replaced by a re-ingested copy with a different frame count.
	replaced := cert("clip-a", FPS{24, 1}, 239, []int64{0}, true)
	replaced.SHA256 = testSHA("clip-a-reencoded")
	if err := VerifyReceipt(rep.Receipt, plan, map[string]MediaCertificate{"clip-a": replaced}); err == nil {
		t.Fatal("receipt accepted after the asset was replaced (new SHA and frame count)")
	}
	// Certificate removed from the catalog.
	if err := VerifyReceipt(rep.Receipt, plan, map[string]MediaCertificate{}); err == nil {
		t.Fatal("receipt accepted with the certificate missing")
	}
}

func TestPlanDigestStableAcrossCertificateOrderAndKeyframeOrder(t *testing.T) {
	c1 := cert("clip-a", FPS{24, 1}, 240, []int64{96, 0, 48}, true)
	c2 := cert("clip-b", FPS{25, 1}, 250, []int64{0, 50}, true)
	plan := Plan{Revision: "rev", ProjectScope: "p1", Policy: "canonical", Placements: []Placement{
		{SceneID: "s1", ClipID: "clip-a", SourceInMS: 0, SourceOutMS: 4000, Resolved: true},
		{SceneID: "s2", ClipID: "clip-b", SourceInMS: 0, SourceOutMS: 4000, Resolved: true},
	}}
	a := Gate2(plan, map[string]MediaCertificate{"clip-a": c1, "clip-b": c2})
	b := Gate2(plan, map[string]MediaCertificate{"clip-b": c2, "clip-a": c1})
	if !a.Valid || !b.Valid {
		t.Fatalf("valid plans rejected: %+v / %+v", a.Violations, b.Violations)
	}
	if a.Receipt.PlanSHA256 != b.Receipt.PlanSHA256 {
		t.Fatalf("plan digest depends on map order: %s vs %s", a.Receipt.PlanSHA256, b.Receipt.PlanSHA256)
	}
	if a.Receipt.ProjectScope != "p1" || a.Receipt.Policy != "canonical" {
		t.Fatalf("receipt lost scope/policy: %+v", a.Receipt)
	}
}

func TestBudgetExceededProducesNoReceipt(t *testing.T) {
	c := cert("clip-a", FPS{24, 1}, 240, []int64{0}, true)
	rep := Gate2(Plan{Revision: "rev", BudgetMS: 3000, Placements: []Placement{{
		SceneID: "s1", ClipID: "clip-a", SourceInMS: 0, SourceOutMS: 4000, Resolved: true,
	}}}, map[string]MediaCertificate{"clip-a": c})
	if rep.Valid || rep.Receipt != nil || len(rep.Violations) != 1 || rep.Violations[0].Code != "budget_exceeded" {
		t.Fatalf("report = %+v, want budget_exceeded without receipt", rep)
	}
}
