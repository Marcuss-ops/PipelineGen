package payloadcheck

import (
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func diversityEnv(items ...scriptpkg.GenerationItemV2) *scriptpkg.GenerationEnvelopeV2 {
	return &scriptpkg.GenerationEnvelopeV2{FinalJob: true, Items: items}
}

func stockItem(id string, minDurationMS int64, bindings ...scriptpkg.StockBindingInput) scriptpkg.GenerationItemV2 {
	return scriptpkg.GenerationItemV2{
		ID: id,
		ScriptParams: scriptpkg.ScriptSpec{
			MinDurationMS: minDurationMS,
			MaxDurationMS: minDurationMS + 60_000,
		},
		Output: scriptpkg.OutputSpec{StockBindings: bindings},
	}
}

func TestStockDiversityRejectsTwoAssetsOnALongFinalJob(t *testing.T) {
	env := diversityEnv(stockItem("item-1", 14*60_000,
		scriptpkg.StockBindingInput{AssetID: "asset-a"},
		scriptpkg.StockBindingInput{AssetID: "asset-a"},
		scriptpkg.StockBindingInput{AssetID: "asset-b"},
	))
	findings := SubmissionErrors(env)
	joined := strings.Join(findings, "\n")
	if !strings.Contains(joined, "STOCK_DIVERSITY_TOO_LOW") {
		t.Fatalf("findings = %v, want STOCK_DIVERSITY_TOO_LOW", findings)
	}
}

func TestStockDiversityAcceptsPoolOrFourAssets(t *testing.T) {
	pool := diversityEnv(stockItem("item-1", 14*60_000,
		scriptpkg.StockBindingInput{AssetID: "asset-a"},
		scriptpkg.StockBindingInput{FolderID: "drive-folder-1"},
	))
	if joined := strings.Join(SubmissionErrors(pool), "\n"); strings.Contains(joined, "STOCK_DIVERSITY_TOO_LOW") {
		t.Fatalf("pool payload refused: %s", joined)
	}
	four := diversityEnv(stockItem("item-1", 14*60_000,
		scriptpkg.StockBindingInput{AssetID: "asset-a"},
		scriptpkg.StockBindingInput{AssetID: "asset-b"},
		scriptpkg.StockBindingInput{AssetID: "asset-c"},
		scriptpkg.StockBindingInput{AssetID: "asset-d"},
	))
	if joined := strings.Join(SubmissionErrors(four), "\n"); strings.Contains(joined, "STOCK_DIVERSITY_TOO_LOW") {
		t.Fatalf("four-asset payload refused: %s", joined)
	}
}

func TestStockDiversityAllowsShortJobWithTwoAssets(t *testing.T) {
	env := diversityEnv(stockItem("item-1", 8*60_000,
		scriptpkg.StockBindingInput{AssetID: "asset-a"},
		scriptpkg.StockBindingInput{AssetID: "asset-b"},
	))
	if joined := strings.Join(SubmissionErrors(env), "\n"); strings.Contains(joined, "STOCK_DIVERSITY_TOO_LOW") {
		t.Fatalf("short payload refused: %s", joined)
	}
}

func TestPreparedFragmentIsRejectedAsStock(t *testing.T) {
	env := diversityEnv(stockItem("item-1", 2*60_000,
		scriptpkg.StockBindingInput{AssetID: "cliprender_abc123"},
	))
	joined := strings.Join(SubmissionErrors(env), "\n")
	if !strings.Contains(joined, "STOCK_BINDING_IS_PREPARED_FRAGMENT") {
		t.Fatalf("findings = %s, want STOCK_BINDING_IS_PREPARED_FRAGMENT", joined)
	}
}
