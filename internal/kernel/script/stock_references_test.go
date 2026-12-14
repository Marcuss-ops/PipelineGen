package script

import "testing"

// Ticket 02: a binding that names an asset AND its folder is ambiguous by
// contract. The verdict must say which declaration wins, so the operator knows
// which key to remove.
func TestStockReferenceAmbiguousRecommendsAsset(t *testing.T) {
	ref := stockReferenceFromBinding("item", "proj", 0, StockBindingInput{
		AssetID:  "planner:3030316537663739:3",
		FolderID: "1GnK8z2-qAoasUrJ0uishXPw-n_btIIvb",
	})
	if ref.Kind != StockReferenceKindAmbiguous {
		t.Fatalf("kind = %q, want ambiguous", ref.Kind)
	}
	if ref.Recommended != "asset:planner:3030316537663739:3" {
		t.Fatalf("recommended = %q", ref.Recommended)
	}
	if len(ref.Declared) != 2 {
		t.Fatalf("declared = %v", ref.Declared)
	}
}

func TestStockReferenceSingleSourceHasNoRecommendation(t *testing.T) {
	ref := stockReferenceFromBinding("item", "proj", 0, StockBindingInput{FolderID: "folder-1"})
	if ref.Kind != StockReferenceKindFolder || ref.ID != "folder-1" {
		t.Fatalf("kind=%q id=%q", ref.Kind, ref.ID)
	}
	if ref.Recommended != "" {
		t.Fatalf("recommended = %q, want empty for a single source", ref.Recommended)
	}
}
