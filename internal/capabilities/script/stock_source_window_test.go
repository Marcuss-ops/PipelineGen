package script

import (
	"context"
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/script/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestStockWindowProblemRefusesWindowLongerThanCertifiedSource(t *testing.T) {
	got := stockWindowProblem("binding item/scene", 0, 4791, 4_041_667)
	if !strings.Contains(got, "STOCK_SOURCE_RANGE_OUT_OF_BOUNDS") {
		t.Fatalf("expected an actionable bounds error, got %q", got)
	}
	if !strings.Contains(got, "durata certificata 4041 ms") {
		t.Fatalf("error must name the certified duration, got %q", got)
	}
	if again := stockWindowProblem("binding item/scene", 0, 4000, 4_041_667); again != "" {
		t.Fatalf("a 4s window on a 4.041s asset must pass, got %q", again)
	}
	if unknown := stockWindowProblem("pool folder", 0, 4791, 0); unknown != "" {
		t.Fatalf("an unmeasured pool must stay unverified, not falsely refused: %q", unknown)
	}
}

// LEAN-02: negative, empty and out-of-bounds windows are three distinct
// preflight verdicts, all mapped to a stable 422 code before enqueue.
func TestStockWindowProblemUsesStableCodesForInvalidRanges(t *testing.T) {
	cases := []struct {
		name       string
		start, end int64
		want       string
	}{
		{"negative", -100, 1000, "SOURCE_RANGE_NEGATIVE"},
		{"end not after start", 1000, 1000, "SOURCE_RANGE_EMPTY"},
		{"end before start", 1000, 500, "SOURCE_RANGE_EMPTY"},
		{"beyond certified", 0, 4791, "STOCK_SOURCE_RANGE_OUT_OF_BOUNDS"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := stockWindowProblem("items[0].source", c.start, c.end, 4_041_667)
			if !strings.Contains(got, c.want) {
				t.Fatalf("problem = %q, want %q", got, c.want)
			}
			if !strings.Contains(got, "items[0].source") {
				t.Fatalf("problem must name the payload path: %q", got)
			}
			if code := contract.GateCodeForMessage(got); code != contract.CodeSourceRange {
				t.Fatalf("gate code = %q, want %q", code, contract.CodeSourceRange)
			}
			if status := contract.Status(contract.GateCodeForMessage(got)); status != 422 {
				t.Fatalf("status = %d, want 422", status)
			}
		})
	}
}

func TestPreflightStockCheckCarriesDeclaredWindow(t *testing.T) {
	h := &HandlerGenerate{preflightStock: fakeStockReader{facts: map[string]StockPreflightFact{
		"asset-short": {DurationUS: 4_041_667, ContentSHA256Len: 64, VideoAssemblyReady: boolPtr(true)},
	}}}
	ref := scriptpkg.StockReference{
		ItemID: "item", SceneID: "scene", Kind: scriptpkg.StockReferenceKindAsset,
		ID: "asset-short", StartMs: 0, EndMs: 4791,
	}
	check := h.preflightStockCheck(context.Background(), ref, map[string]string{})
	if !hasProblemContaining(check.Problems, "STOCK_SOURCE_RANGE_OUT_OF_BOUNDS") {
		t.Fatalf("declared window must be checked before render: %v", check.Problems)
	}
}

func TestStockPoolWindowUsesShortestCertifiedAsset(t *testing.T) {
	h := &HandlerGenerate{preflightFolders: fakeFolderReader{poolFacts: map[string]StockPoolPreflightFact{
		"folder": {DriveFiles: 2, Certified: 2, MinDurationUS: 4_041_667},
	}}}
	ref := scriptpkg.StockReference{
		ItemID: "item", Kind: scriptpkg.StockReferenceKindFolder,
		ID: "folder", PoolSlot: true, StartMs: 0, EndMs: 5000,
	}
	var check stockPreflightCheck
	h.checkStockPool(context.Background(), ref, &check)
	if !hasProblemContaining(check.Problems, "STOCK_SOURCE_RANGE_OUT_OF_BOUNDS") {
		t.Fatalf("a 5s pool window with a 4.04s candidate must be refused: %v", check.Problems)
	}
}

func boolPtr(value bool) *bool { return &value }

func hasProblemContaining(problems []string, needle string) bool {
	for _, problem := range problems {
		if strings.Contains(problem, needle) {
			return true
		}
	}
	return false
}

// TestPreflightAssetFailuresCarryTypedCodes pins TP-02: the preflight report
// must name the exact failure class (unregistered asset, unverified duration,
// catalog probe timeout) instead of a generic refusal that reads like an
// infrastructure incident.
func TestPreflightAssetFailuresCarryTypedCodes(t *testing.T) {
	missing := preflightAssetCheck(context.Background(), fakeAssetReader{}, scriptpkg.ClipRequirement{ClipID: "unregistered"})
	if !hasProblemContaining(missing.Problems, "ASSET_NOT_REGISTERED") {
		t.Fatalf("missing asset must be ASSET_NOT_REGISTERED: %v", missing.Problems)
	}

	unverified := preflightAssetCheck(context.Background(), fakeAssetReader{facts: map[string]AssetPreflightFact{
		"clip-no-duration": {ClipID: "clip-no-duration", MediaType: "video", LifecycleState: "ACTIVE", AssetState: "READY", DurationMS: 0},
	}}, scriptpkg.ClipRequirement{ClipID: "clip-no-duration"})
	if !hasProblemContaining(unverified.Problems, "ASSET_DURATION_UNVERIFIED") {
		t.Fatalf("missing duration must be ASSET_DURATION_UNVERIFIED: %v", unverified.Problems)
	}

	timedOut := preflightAssetCheck(context.Background(), failingAssetReader{err: context.DeadlineExceeded}, scriptpkg.ClipRequirement{ClipID: "clip-slow"})
	if !hasProblemContaining(timedOut.Problems, "ASSET_PROBE_TIMEOUT") {
		t.Fatalf("probe deadline must be ASSET_PROBE_TIMEOUT: %v", timedOut.Problems)
	}
}

type failingAssetReader struct{ err error }

func (f failingAssetReader) PreflightAssetFacts(context.Context, string) (AssetPreflightFact, bool, error) {
	return AssetPreflightFact{}, false, f.err
}
