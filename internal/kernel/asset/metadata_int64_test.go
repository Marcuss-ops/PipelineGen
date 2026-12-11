package asset_test

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
)

// Ticket asset-semantic-hardening/01: one parser must read the same value the
// same way whether it was stored as int, int32, float64, json.Number or a
// decimal string. The historical split reported 763877 to MetadataInt and 0 to
// Asset.GetMetadataInt for the same row.
func TestMetadataIntReadsEveryNumericSpelling(t *testing.T) {
	tests := []struct {
		name string
		raw  any
		want int
	}{
		{"int", 763877, 763877},
		{"int32", int32(763877), 763877},
		{"int64", int64(763877), 763877},
		{"float integral", float64(763877), 763877},
		{"json number", json.Number("763877"), 763877},
		{"decimal string", "763877", 763877},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			meta := map[string]any{"size_bytes": tt.raw}
			if got := asset.MetadataInt(meta, "size_bytes"); got != tt.want {
				t.Fatalf("MetadataInt = %d, want %d", got, tt.want)
			}
			a := &asset.Asset{Metadata: meta}
			if got := a.GetMetadataInt("size_bytes"); got != tt.want {
				t.Fatalf("GetMetadataInt = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestMetadataInt64RejectsInexactAndMalformedValues(t *testing.T) {
	tests := []struct {
		name string
		raw  any
		ok   bool
		want int64
	}{
		{"int64", int64(763877), true, 763877},
		{"int32", int32(763877), true, 763877},
		{"integral float", float64(763877), true, 763877},
		{"decimal string", "763877", true, 763877},
		{"integral decimal string", "763877.0", true, 763877},
		{"json number", json.Number("763877"), true, 763877},
		{"negative", int64(-1), true, -1},
		{"fractional", 763877.5, false, 0},
		{"fractional string", "763877.5", false, 0},
		{"malformed", "not-a-number", false, 0},
		{"nan", math.NaN(), false, 0},
		{"inf", math.Inf(1), false, 0},
		{"overflow", math.MaxFloat64, false, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := asset.MetadataInt64(map[string]any{"size_bytes": tt.raw}, "size_bytes")
			if ok != tt.ok || got != tt.want {
				t.Fatalf("MetadataInt64 = (%d, %v), want (%d, %v)", got, ok, tt.want, tt.ok)
			}
		})
	}
	if _, ok := asset.MetadataInt64(nil, "size_bytes"); ok {
		t.Fatal("a nil metadata map must not produce a value")
	}
	if _, ok := asset.MetadataInt64(map[string]any{}, "size_bytes"); ok {
		t.Fatal("a missing key must not produce a value")
	}
}

func TestAssetSizeBytesUsesStrictInt64AndAcceptsLegacyStrings(t *testing.T) {
	tests := []struct {
		name string
		meta asset.Metadata
		want int64
	}{
		{"canonical number", asset.Metadata{"size_bytes": int64(763877)}, 763877},
		{"historical string", asset.Metadata{"size_bytes": "763877"}, 763877},
		{"int32", asset.Metadata{"size_bytes": int32(763877)}, 763877},
		{"fractional is unknown", asset.Metadata{"size_bytes": 763877.5}, 0},
		{"negative is unknown", asset.Metadata{"size_bytes": int64(-4)}, 0},
		{"malformed is unknown", asset.Metadata{"size_bytes": "763 877"}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := &asset.Asset{Metadata: tt.meta}
			if got := a.SizeBytes(); got != tt.want {
				t.Fatalf("SizeBytes = %d, want %d", got, tt.want)
			}
		})
	}
	var nilAsset *asset.Asset
	if got := nilAsset.SizeBytes(); got != 0 {
		t.Fatalf("nil SizeBytes = %d, want 0", got)
	}
}

func TestSetSizeBytesWritesANumber(t *testing.T) {
	a := &asset.Asset{}
	a.SetSizeBytes(763877)
	raw, ok := a.Metadata["size_bytes"].(int64)
	if !ok || raw != 763877 {
		t.Fatalf("stored size_bytes = %T %v, want int64 763877", a.Metadata["size_bytes"], a.Metadata["size_bytes"])
	}
	if got := a.SizeBytes(); got != 763877 {
		t.Fatalf("SizeBytes round-trip = %d", got)
	}
}
