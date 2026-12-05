package model

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// benchFingerprintPlan is a 4-item plan whose params carry the shapes that make
// the canonical round trip necessary: a generic map and a typed []ChainSegment
// (which marshals in Go field order in memory and as a sorted-key map after a
// decode). Five scenes x four items is the production shape the overlay digest
// walks on every handoff.
func benchFingerprintPlan() OverlayPlan {
	items := make([]OverlayItem, 0, 4)
	for i := 0; i < 4; i++ {
		items = append(items, OverlayItem{
			ID:         fmt.Sprintf("item-%d", i),
			Kind:       "text",
			TemplateID: "phrase_chain",
			Text:       "Milton Hershey costruì un impero sul cioccolato, ma non frequentò mai la sua stessa scuola.",
			StartUS:    int64(i) * 3_000_000,
			DurationUS: 3_000_000,
			AssetRefs: []OverlayAssetRef{
				{SHA256: strings.Repeat("a", 64)},
				{SHA256: strings.Repeat("b", 64)},
			},
			Params: map[string]any{
				"chain_mode":        "sequential",
				"chain_preserve_ps": true,
				"chain_segments": []ChainSegment{
					{Text: "primo", StartUS: 0, DurationUS: 1_500_000},
					{Text: "secondo", StartUS: 1_500_000, DurationUS: 1_500_000},
				},
				"motion_params": map[string]any{"ease": "in_out", "duration_ms": 600},
			},
		})
	}
	return OverlayPlan{
		Width: 1920, Height: 1080, FPSNum: 30, FPSDen: 1,
		RendererVersion: "chronon",
		Items:           items,
	}
}

// BenchmarkComputeRenderKey isolates the per-item identity cost that dominates
// overlay handoff (Marshal -> generic decode -> Marshal, per item).
func BenchmarkComputeRenderKey(b *testing.B) {
	plan := benchFingerprintPlan()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, item := range plan.Items {
			_ = ComputeRenderKey(plan, item)
		}
	}
}

// benchDecodedPlan is the same plan after the durable checkpoint round trip:
// every param value is a generic JSON value (map/[]any/float64/bool/string).
// This is the shape the handoff actually hashes.
func benchDecodedPlan() OverlayPlan {
	plan := benchFingerprintPlan()
	raw, err := json.Marshal(plan.Items[0].Params)
	if err != nil {
		panic(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		panic(err)
	}
	for i := range plan.Items {
		plan.Items[i].Params = decoded
	}
	return plan
}

// BenchmarkComputeRenderKeyDecoded isolates the same cost on the decoded
// (production handoff) param shape.
func BenchmarkComputeRenderKeyDecoded(b *testing.B) {
	plan := benchDecodedPlan()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, item := range plan.Items {
			_ = ComputeRenderKey(plan, item)
		}
	}
}

// BenchmarkPlanFingerprint isolates the plan-level fingerprint, which also
// canonicalizes every item's params.
func BenchmarkPlanFingerprint(b *testing.B) {
	plan := benchFingerprintPlan()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = plan.FingerprintValue()
	}
}
