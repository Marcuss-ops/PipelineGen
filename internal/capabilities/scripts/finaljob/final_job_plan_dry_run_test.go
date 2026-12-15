package finaljob

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	kerneljob "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
)

// dryRunFixture builds a real sealed plan (the same builder and seal the hand-off
// uses) plus the runtime asset list that would travel with it. A dry-run test
// that hand-wrote a plan would prove nothing about the documents production
// produces.
func dryRunFixture(t *testing.T) (FinalJobCompiledPlan, []kerneljob.RuntimeAssetV1) {
	t.Helper()
	videoSHA := strings.Repeat("a", 64)
	audioSHA := strings.Repeat("b", 64)
	scenes := []FinalJobRemoteScene{{
		SceneID:         "scene-0000",
		DurationSeconds: 5,
		Kind:            "stock",
		Stock: map[string]any{
			"asset_id": "base-video", "sha256": videoSHA, "size_bytes": int64(1000),
			"duration_ms": int64(5000), "start_ms": int64(0),
		},
	}}
	audio := contract.FinalAudioReference{
		DurationUS: 5_000_000, DurationMS: 5000, CopyEligible: true, FinalMix: true,
		PlanSHA256: strings.Repeat("d", 64),
	}
	audioRef := map[string]any{
		"asset_id": "final-audio", "sha256": audioSHA, "size_bytes": int64(200),
		"duration_ms": int64(5000),
	}
	plan, stockAssetIDs, err := buildFinalJobCompiledPlan(scenes, nil, nil, audio, audioRef, 5_000_000, "", nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := finalJobSealCompiledPlan(plan, scenes, stockAssetIDs); err != nil {
		t.Fatalf("seal: %v", err)
	}
	if len(plan.VideoTracks) == 0 || len(plan.VideoTracks[0].Segments) == 0 {
		t.Fatalf("fixture produced no video segments")
	}
	return *plan, []kerneljob.RuntimeAssetV1{
		{
			AssetID: "base-video", SHA256: videoSHA, SizeBytes: 1000, Kind: "video", Role: "stock",
			URL: "https://example.invalid/base.mp4",
			Additional: map[string]json.RawMessage{
				"duration_us":   json.RawMessage("5000000"),
				"copy_eligible": json.RawMessage("true"),
			},
		},
		{
			AssetID: "final-audio", SHA256: audioSHA, SizeBytes: 200, Kind: "final_audio", Role: "final_audio",
			URL:        "https://example.invalid/final.m4a",
			Additional: map[string]json.RawMessage{"duration_us": json.RawMessage("5000000")},
		},
	}
}

func runtimeAssetByID(t *testing.T, assets []kerneljob.RuntimeAssetV1, id string) *kerneljob.RuntimeAssetV1 {
	t.Helper()
	for i := range assets {
		if assets[i].AssetID == id {
			return &assets[i]
		}
	}
	t.Fatalf("fixture has no runtime asset %q", id)
	return nil
}

// A sealed plan whose assets the payload can actually deliver is green, and a
// green dry-run must carry no error: this is the r17b/v30 case the gate may
// never refuse.
func TestFinalJobPlanDryRunPassesASealedPlanWithResolvableAssets(t *testing.T) {
	plan, assets := dryRunFixture(t)
	report := DryRunFinalJobPlan(plan, assets)
	if err := report.Error(); err != nil {
		t.Fatalf("dry-run refused a valid plan: %v", err)
	}
	if !report.OK() {
		t.Fatalf("report = %+v, want OK", report)
	}
	if report.Segments == 0 || report.Assets != len(plan.Assets) {
		t.Fatalf("report = %+v, want every segment and asset accounted for", report)
	}
}

// The master_asset_bridge failure class: the plan binds an asset the runtime
// payload does not carry, so the Master has no bytes to resolve.
func TestFinalJobPlanDryRunRefusesAPlanAssetMissingFromThePayload(t *testing.T) {
	plan, assets := dryRunFixture(t)
	assets = assets[:1] // drop final-audio
	report := DryRunFinalJobPlan(plan, assets)
	if report.OK() {
		t.Fatalf("report = %+v, want a refusal", report)
	}
	if !hasDryRunIssue(report, DryRunCodeAssetMissing, "final-audio") {
		t.Fatalf("issues = %+v, want %s for final-audio", report.Issues, DryRunCodeAssetMissing)
	}
	if err := report.Error(); err == nil || !strings.Contains(err.Error(), DryRunCodeAssetMissing) {
		t.Fatalf("error = %v, want the code in the sentence", err)
	}
	if len(report.AssetDetails) != 1 || report.AssetDetails[0].AssetID != "final-audio" {
		t.Fatalf("asset_details = %+v, want the four-state detail for final-audio", report.AssetDetails)
	}
	if detail := report.AssetDetails[0]; detail.Responsible != AssetComponentProducer || len(detail.States) != 4 {
		t.Fatalf("asset detail = %+v, want producer receipt as the missing state", detail)
	}
}

func TestFinalJobPlanDryRunRefusesASHA256Mismatch(t *testing.T) {
	plan, assets := dryRunFixture(t)
	runtimeAssetByID(t, assets, "base-video").SHA256 = strings.Repeat("c", 64)
	report := DryRunFinalJobPlan(plan, assets)
	if !hasDryRunIssue(report, DryRunCodeAssetSHA, "base-video") {
		t.Fatalf("issues = %+v, want %s", report.Issues, DryRunCodeAssetSHA)
	}
}

// A plan asset without Drive id, URL or source_uri degrades to the legacy
// asset bridge, which knows only the Producer's catalog.
func TestFinalJobPlanDryRunRefusesAnAssetWithoutLocator(t *testing.T) {
	plan, assets := dryRunFixture(t)
	asset := runtimeAssetByID(t, assets, "base-video")
	asset.URL, asset.SourceURI, asset.DriveFileID = "", "", ""
	report := DryRunFinalJobPlan(plan, assets)
	if !hasDryRunIssue(report, DryRunCodeAssetLocator, "base-video") {
		t.Fatalf("issues = %+v, want %s", report.Issues, DryRunCodeAssetLocator)
	}
}

func TestFinalJobPlanDryRunRefusesAnAssetWithoutSize(t *testing.T) {
	plan, assets := dryRunFixture(t)
	runtimeAssetByID(t, assets, "base-video").SizeBytes = 0
	report := DryRunFinalJobPlan(plan, assets)
	if !hasDryRunIssue(report, DryRunCodeAssetSize, "base-video") {
		t.Fatalf("issues = %+v, want %s", report.Issues, DryRunCodeAssetSize)
	}
}

// A source window longer than the declared asset duration asks the Master for
// frames that do not exist: the exact failure the audit measured after 10-17ms
// of drift at the end of a run.
func TestFinalJobPlanDryRunRefusesASourceWindowBeyondTheAsset(t *testing.T) {
	plan, assets := dryRunFixture(t)
	asset := runtimeAssetByID(t, assets, "base-video")
	asset.Additional["duration_us"] = json.RawMessage("1000000") // 1s against a 5s window
	report := DryRunFinalJobPlan(plan, assets)
	if !hasDryRunIssue(report, DryRunCodeSourceWindow, "video_tracks[0].segments[0]") {
		t.Fatalf("issues = %+v, want %s", report.Issues, DryRunCodeSourceWindow)
	}
}

// The frame grid is the seal's own verdict, reused: a track longer than the
// audio timeline is refused with the padding code, not with a copy of the rule.
func TestFinalJobPlanDryRunRefusesAFrameGridOverrun(t *testing.T) {
	plan, assets := dryRunFixture(t)
	plan.VideoTracks[0].Segments[0].FrameCount += 10
	report := DryRunFinalJobPlan(plan, assets)
	if !hasDryRunIssue(report, DryRunCodeFrameGrid, "video_tracks") {
		t.Fatalf("issues = %+v, want %s", report.Issues, DryRunCodeFrameGrid)
	}
}

// copy_eligible=false is a fact the Master's copy-only assembler cannot absorb,
// but the plan still carries the asset. It warns instead of refusing: only the
// byte-level profile gate (ticket 05) may turn that into a hard failure.
func TestFinalJobPlanDryRunWarnsWhenCopyEligibilityIsDeclaredFalse(t *testing.T) {
	plan, assets := dryRunFixture(t)
	runtimeAssetByID(t, assets, "base-video").Additional["copy_eligible"] = json.RawMessage("false")
	report := DryRunFinalJobPlan(plan, assets)
	if !report.OK() {
		t.Fatalf("report = %+v, a declared copy_eligible=false must not block", report)
	}
	if len(report.Warnings) == 0 || report.Warnings[0].Code != DryRunCodeCopyEligibility {
		t.Fatalf("warnings = %+v, want %s", report.Warnings, DryRunCodeCopyEligibility)
	}
}

// Without a declared duration the dry-run cannot bounds-check a window, and it
// says so instead of inventing a green check.
func TestFinalJobPlanDryRunReportsUnknownDurationAsUnverified(t *testing.T) {
	plan, assets := dryRunFixture(t)
	asset := runtimeAssetByID(t, assets, "base-video")
	delete(asset.Additional, "duration_us")
	for i := range plan.Assets {
		if plan.Assets[i].AssetID == "base-video" {
			plan.Assets[i].DurationUS = 0
		}
	}
	report := DryRunFinalJobPlan(plan, assets)
	if !report.OK() {
		t.Fatalf("report = %+v, an undeclared duration must not block", report)
	}
	if len(report.Unverified) == 0 {
		t.Fatalf("report = %+v, want the undeclared duration reported as unverified", report)
	}
}

func hasDryRunIssue(report DryRunReport, code, field string) bool {
	for _, issue := range report.Issues {
		if issue.Code == code && strings.Contains(issue.Field, field) {
			return true
		}
	}
	return false
}
