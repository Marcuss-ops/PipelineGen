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
