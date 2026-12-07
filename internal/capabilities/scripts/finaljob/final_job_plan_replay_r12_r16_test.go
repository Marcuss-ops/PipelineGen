package finaljob

import (
	"strings"
	"testing"
	"time"

	kerneljob "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/finaljob"
)

// Ticket 07 replay matrix: the five Al Bano/Romina runs r12–r16 died late (four
// in PUBLISHING_DOCUMENTS) after TTS, NLP and render. Each case below rebuilds
// the shape the Producer handed off, using the exact values the production job
// recorded in `jobs.error`, and runs the same dry-run the hand-off runs.
//
// The recorded failures (refactored/data/jobs/jobs.db.sqlite, 2026-12-06):
//
//	r12 job_1796580843322177430_824084d6  "resolve assets: asset 17: … asset not found (source=master_asset_bridge)"
//	r13 job_1796581751753282761_a335dac3  "overlay render … ipc dial /run/chronon3d/chronon.sock: connection refused"
//	r14 job_1796582417288404551_7f3b09bb  "stock segment \"segment-0287\" source_duration_us=5000000 does not match frame_count=121 at 24/1 fps (expected 5041666)"
//	r15 job_1796583365632551776_80f62ea0  "final_job stock runtime asset \"d90175…8614\" has no Drive identity"
//	r16 job_1796584099478799277_4c7110d0  "video.assemble.copy.v1: prepared asset certification failed: segment \"segment-0005\" manifest binding is not exact"
//
// The matrix is split by what a plan CAN decide. Four of the five are refused
// from the plan plus the runtime asset list; r13 is not a plan defect at all —
// refusing it would mean inventing a verdict about a daemon's socket. r14 was
// the last open cell: it needed the stock/prepared provenance, which the plan
// does not carry but the runtime asset does (see
// TestFinalJobPlanReplayR14StockFrameGridShortfallIsRefused).
const (
	replayR12AssetID = "1ab722c570ce0cdddf4cedf2c88a751d3ce866011f5f5a0e6a171f6dadbf307b"
	replayR15SHA     = "d901753c97fc25dc70af574f7fd1186ac0f782d4f0f0bed8f63090890ece8614"
	replayR14Segment = "segment-0287"
	replayR16Segment = "segment-0005"
)

// r14 certified a 5,000,000µs window against 121 frames at 24/1 fps. The Master
// computes 121 * 1e6 / 24 = 5,041,666µs and refused the hand-off.
const (
	replaySourceDurationUS = 5_000_000
	replayR14Frames        = 121
	// replayR14TimelineUS is the smallest timeline that holds 121 frames plus
	// the allowed final hold frame at 24/1 fps.
	replayR14TimelineUS = 5_083_333
)

// TestFinalJobPlanReplayR12AssetWithoutLocatorIsRefused replays r12: the
// hand-off carried the asset without a Drive id, URL or source_uri, so the
// Master fell back to the Producer's asset bridge and got "asset not found"
// after five minutes of work. The dry-run must name the asset instead.
func TestFinalJobPlanReplayR12AssetWithoutLocatorIsRefused(t *testing.T) {
	plan, assets := dryRunFixture(t)
	for i := range assets {
		if assets[i].AssetID == "base-video" {
			assets[i].AssetID = replayR12AssetID
			assets[i].DriveFileID, assets[i].URL, assets[i].SourceURI = "", "", ""
		}
	}
	for i := range plan.Assets {
		if plan.Assets[i].AssetID == "base-video" {
			plan.Assets[i].AssetID = replayR12AssetID
		}
	}
	plan.VideoTracks[0].Segments[0].AssetID = replayR12AssetID

	start := time.Now()
	report := DryRunFinalJobPlan(plan, assets)
	elapsed := time.Since(start)
	if !hasDryRunIssue(report, DryRunCodeAssetLocator, replayR12AssetID) {
		t.Fatalf("r12 must be refused with %s for the bridge-fallback asset, got %+v", DryRunCodeAssetLocator, report.Issues)
	}
	t.Logf("r12 refused in %s: %v", elapsed, report.Error())
}

// r14ReplayPlan builds r14's production shape: a stock placement of 121 frames
// certified against a 5,000,000µs window (120 frames at 24/1 fps). The timeline
// is widened so the placement's overrun does not mask the question with an
// unrelated coverage error.
func r14ReplayPlan(t *testing.T) (FinalJobCompiledPlan, []kerneljob.RuntimeAssetV1) {
	t.Helper()
	plan, assets := dryRunFixture(t)
	segment := &plan.VideoTracks[0].Segments[0]
	segment.SegmentID = replayR14Segment
	segment.FrameCount = replayR14Frames
	segment.SourceDurationUS = replaySourceDurationUS
	plan.DurationUS = replayR14TimelineUS
	plan.FinalAudio.DurationUS = replayR14TimelineUS
	for i := range plan.Assets {
		if plan.Assets[i].AssetID == "final-audio" {
			plan.Assets[i].DurationUS = replayR14TimelineUS
		}
	}
	return plan, assets
}

// TestFinalJobPlanReplayR14StockFrameGridShortfallIsRefused closes the one gap
// the matrix carried on 2026-12-07. The seal cannot decide it — the compiled
// plan does not record stock vs prepared, and the cloned-trailing-frame
// tolerance exists for prepared fragments the Producer trims itself. The dry-run
// can decide it, because the runtime asset says how the Master transports the
// bytes: for a stock placement the segment is packet-copied whole and must span
// the exact frame grid.
func TestFinalJobPlanReplayR14StockFrameGridShortfallIsRefused(t *testing.T) {
	plan, assets := r14ReplayPlan(t)

	start := time.Now()
	report := DryRunFinalJobPlan(plan, assets)
	elapsed := time.Since(start)
	if !hasDryRunIssue(report, DryRunCodeStockFrameGrid, replayR14Segment) {
		t.Fatalf("r14 must be refused with %s, got %+v", DryRunCodeStockFrameGrid, report.Issues)
	}
	t.Logf("r14 refused in %s: %v", elapsed, report.Error())
}

// TestFinalJobPlanReplayR14PreparedCloneTailStaysGreen is the other half of the
// same decision: the identical frame grid is legitimate when the Producer
// prepares the fragment, because the preparer clones the missing tail frame.
// Denying the tolerance to everything would be a false positive on the prepared
// clips the allowance exists for.
func TestFinalJobPlanReplayR14PreparedCloneTailStaysGreen(t *testing.T) {
	plan, assets := r14ReplayPlan(t)
	for i := range assets {
		if assets[i].AssetID == "base-video" {
			assets[i].Role = "video"
		}
	}
	report := DryRunFinalJobPlan(plan, assets)
	if hasDryRunIssue(report, DryRunCodeStockFrameGrid, replayR14Segment) {
		t.Fatalf("a prepared placement keeps the cloned-tail tolerance: %+v", report.Issues)
	}
	if err := report.Error(); err != nil {
		t.Fatalf("a prepared placement with a cloned tail must stay green: %v", err)
	}
}

// TestFinalJobPlanReplayR15StockAssetWithoutDriveIdentityIsRefused replays r15:
// the runtime asset carried its SHA-256 but no Drive identity. The Master
// refused it after six minutes of upstream work.
func TestFinalJobPlanReplayR15StockAssetWithoutDriveIdentityIsRefused(t *testing.T) {
	plan, assets := dryRunFixture(t)
	for i := range assets {
		if assets[i].AssetID == "base-video" {
			assets[i].SHA256 = replayR15SHA
			assets[i].DriveFileID, assets[i].URL, assets[i].SourceURI = "", "", ""
		}
	}
	for i := range plan.Assets {
		if plan.Assets[i].AssetID == "base-video" {
			plan.Assets[i].SHA256 = replayR15SHA
		}
	}
	plan.VideoTracks[0].Segments[0].SHA256 = replayR15SHA

	start := time.Now()
	report := DryRunFinalJobPlan(plan, assets)
	elapsed := time.Since(start)
	if !hasDryRunIssue(report, DryRunCodeAssetLocator, "base-video") {
		t.Fatalf("r15 must be refused with %s, got %+v", DryRunCodeAssetLocator, report.Issues)
	}
	t.Logf("r15 refused in %s: %v", elapsed, report.Error())
}

// TestFinalJobPlanReplayR16ManifestBindingDivergenceIsRefused replays r16: the
// copy executor found segment-0005's manifest binding not exact. The same
// exactness rule is the seal's, so the dry-run must refuse it before PREPARE.
func TestFinalJobPlanReplayR16ManifestBindingDivergenceIsRefused(t *testing.T) {
	plan, assets := dryRunFixture(t)
	segment := &plan.VideoTracks[0].Segments[0]
	segment.SegmentID = replayR16Segment

	// Two plan assets certifying the same bytes: the Master cannot tell which
	// manifest entry segment-0005 is bound to.
	duplicate := plan.Assets[0]
	duplicate.AssetID = "stock-tail-" + replayR16Segment
	duplicate.AssetKey = ""
	plan.Assets = append(plan.Assets, duplicate)

	start := time.Now()
	report := DryRunFinalJobPlan(plan, assets)
	elapsed := time.Since(start)
	if !hasDryRunIssue(report, DryRunCodeBinding, "assets") {
		t.Fatalf("r16 must be refused with %s, got %+v", DryRunCodeBinding, report.Issues)
	}
	t.Logf("r16 refused in %s: %v", elapsed, report.Error())
}

// TestFinalJobPlanReplayR13OverlayProviderOutageIsNotAPlanDefect replays r13,
// and must NOT refuse it: that run died because the Chronon3D IPC socket was
// closed during COMPILING_AUDIO, not because the plan was wrong. A dry-run that
// refused this shape would be guessing about a daemon.
func TestFinalJobPlanReplayR13OverlayProviderOutageIsNotAPlanDefect(t *testing.T) {
	plan, assets := dryRunFixture(t)
	report := DryRunFinalJobPlan(plan, assets)
	if err := report.Error(); err != nil {
		t.Fatalf("r13 is a provider outage, not a plan defect: %v", err)
	}
	for _, check := range report.Checks {
		if strings.Contains(check, "overlay") || strings.Contains(check, "provider") {
			t.Fatalf("dry-run claims a check it cannot run: %q", check)
		}
	}
}

// TestFinalJobPlanReplayPassesTheGoodRunsAndStaysFast keeps the other half of
// the claim: the payloads that must pass (r17b, v30 shapes) stay green, and the
// matrix costs microseconds instead of the 31.5 minutes the five failures
// burned.
func TestFinalJobPlanReplayPassesTheGoodRunsAndStaysFast(t *testing.T) {
	start := time.Now()
	for i := 0; i < 5; i++ {
		plan, assets := dryRunFixture(t)
		if err := DryRunFinalJobPlan(plan, assets).Error(); err != nil {
			t.Fatalf("a valid sealed plan (r17b/v30 shape) must stay green: %v", err)
		}
	}
	if elapsed := time.Since(start); elapsed > 10*time.Second {
		t.Fatalf("five replays took %s, over the 10s budget", elapsed)
	}
}
