package script

import (
	"encoding/json"
	"strings"
	"testing"
)

// Ticket 02: index 0 is a legal position, so the decoder must remember whether
// the payload actually declared "index". A segment-only binding must not be
// treated as an explicit position 0.
func TestStockBindingInputRecordsIndexPresence(t *testing.T) {
	var withZero StockBindingInput
	if err := json.Unmarshal([]byte(`{"index":0,"segment_id":"epilogo-finale","folder_id":"f"}`), &withZero); err != nil {
		t.Fatal(err)
	}
	if !withZero.IndexSet || withZero.Index != 0 {
		t.Fatalf("explicit index 0 not recorded: %+v", withZero)
	}
	var withoutIndex StockBindingInput
	if err := json.Unmarshal([]byte(`{"segment_id":"epilogo-finale","folder_id":"f"}`), &withoutIndex); err != nil {
		t.Fatal(err)
	}
	if withoutIndex.IndexSet {
		t.Fatalf("absent index marked as declared: %+v", withoutIndex)
	}
	if withoutIndex.SegmentID != "epilogo-finale" {
		t.Fatalf("segment_id not decoded: %+v", withoutIndex)
	}
	encoded, err := json.Marshal(withZero)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "IndexSet") || strings.Contains(string(encoded), "index_set") {
		t.Fatalf("decoder-only field leaked to the wire: %s", encoded)
	}
	var roundTrip StockBindingInput
	if err := json.Unmarshal(encoded, &roundTrip); err != nil {
		t.Fatal(err)
	}
	if roundTrip.Index != 0 || !roundTrip.IndexSet || roundTrip.SegmentID != withZero.SegmentID || roundTrip.FolderID != withZero.FolderID {
		t.Fatalf("round trip changed the binding: %+v", roundTrip)
	}
}

// Ticket 02: a durable round trip must not invent "index":0 for a binding that
// named only a segment. The validation run of 2026-12-06 failed exactly there:
// the stored binding claimed position 0 while the epilogue sat at position 2.
func TestStockBindingInputMarshalKeepsAbsentIndexAbsent(t *testing.T) {
	var binding StockBindingInput
	if err := json.Unmarshal([]byte(`{"segment_id":"epilogo-01","folder_id":"f"}`), &binding); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(binding)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), `"index"`) {
		t.Fatalf("identity-only binding gained a position on the wire: %s", encoded)
	}
	var roundTrip StockBindingInput
	if err := json.Unmarshal(encoded, &roundTrip); err != nil {
		t.Fatal(err)
	}
	if roundTrip.IndexSet {
		t.Fatalf("round trip fabricated an explicit index: %+v", roundTrip)
	}

	// An explicit zero is a legal position and must survive the round trip.
	explicit := StockBindingInput{Index: 0, IndexSet: true, SegmentID: "epilogo-01"}
	encoded, err = json.Marshal(explicit)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"index":0`) {
		t.Fatalf("explicit index 0 disappeared from the wire: %s", encoded)
	}
	var explicitRoundTrip StockBindingInput
	if err := json.Unmarshal(encoded, &explicitRoundTrip); err != nil {
		t.Fatal(err)
	}
	if !explicitRoundTrip.IndexSet || explicitRoundTrip.Index != 0 {
		t.Fatalf("explicit index 0 lost its presence: %+v", explicitRoundTrip)
	}

	// A programmatic non-zero index is still written and decoded as declared.
	positional := StockBindingInput{Index: 44, FolderID: "f"}
	encoded, err = json.Marshal(positional)
	if err != nil {
		t.Fatal(err)
	}
	var positionalRoundTrip StockBindingInput
	if err := json.Unmarshal(encoded, &positionalRoundTrip); err != nil {
		t.Fatal(err)
	}
	if !positionalRoundTrip.IndexSet || positionalRoundTrip.Index != 44 {
		t.Fatalf("programmatic index 44 did not survive: %s -> %+v", encoded, positionalRoundTrip)
	}
}

// Ticket 12: a folder-only binding is a pool by construction. Requiring the
// caller to repeat stock_pool_slot produced payloads that preflight accepted
// and the final job then rejected as "a folder used as a clip".
func TestStockBindingInputIsPoolInfersFromFolderOnly(t *testing.T) {
	cases := []struct {
		name string
		in   StockBindingInput
		want bool
	}{
		{"explicit pool", StockBindingInput{PoolSlot: true}, true},
		{"folder id only", StockBindingInput{FolderID: "1QoYtmTOUHD0w7aLNDCx846StULFEHJDI"}, true},
		{"folder link only", StockBindingInput{FolderLink: "https://drive.google.com/drive/folders/abc"}, true},
		{"concrete asset", StockBindingInput{AssetID: "yt_abc_1_2_v1", FolderID: "folder-as-provenance"}, false},
		{"concrete drive file", StockBindingInput{DriveLink: "https://drive.google.com/file/d/abc/view"}, false},
		{"no source", StockBindingInput{}, false},
	}
	for _, tc := range cases {
		if got := tc.in.IsPool(); got != tc.want {
			t.Fatalf("%s: IsPool() = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestStockReferenceInheritsFolderPoolSlot(t *testing.T) {
	ref := stockReferenceFromBinding("item", "progetto", 0, StockBindingInput{
		FolderID: "1QoYtmTOUHD0w7aLNDCx846StULFEHJDI", SegmentID: "epilogo-finale",
	})
	if ref.Kind != StockReferenceKindFolder || ref.ID == "" {
		t.Fatalf("folder binding not normalized: %+v", ref)
	}
	if !ref.PoolSlot {
		t.Fatalf("folder-only binding not promoted to a pool slot: %+v", ref)
	}
	concrete := stockReferenceFromBinding("item", "progetto", 1, StockBindingInput{
		AssetID: "yt_abc_1_2_v1",
	})
	if concrete.PoolSlot {
		t.Fatalf("concrete asset wrongly marked as a pool: %+v", concrete)
	}
}
