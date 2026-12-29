package scriptpreflight

import (
	"context"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/mediamemory"
)

type bindingLookupStub struct {
	rows []mediamemory.MediaBinding
	err  error
}

func (s bindingLookupStub) ListByAsset(context.Context, string) ([]mediamemory.MediaBinding, error) {
	return s.rows, s.err
}

// LEAN-06: a media_bindings row whose media_assets row vanished is a bridge
// failure. The adapter must say so instead of reporting a plain missing asset.
func TestScriptAssetPreflightGateMarksOrphanBridgeBinding(t *testing.T) {
	gate := NewScriptAssetPreflightGateWithBindings(
		preflightInventoryStub{inspection: nil},
		bindingLookupStub{rows: []mediamemory.MediaBinding{{ID: "binding-1", AssetID: "clip-orphan"}}},
	)
	fact, found, err := gate.PreflightAssetFacts(context.Background(), "clip-orphan")
	if err != nil {
		t.Fatalf("PreflightAssetFacts: %v", err)
	}
	if found {
		t.Fatal("an orphan binding has no catalog row, so found must stay false")
	}
	if !fact.BindingOrphan {
		t.Fatalf("binding orphan not marked: %+v", fact)
	}
}

func TestScriptAssetPreflightGateKeepsPlainMissingAssetWhenNoBinding(t *testing.T) {
	gate := NewScriptAssetPreflightGateWithBindings(
		preflightInventoryStub{inspection: nil},
		bindingLookupStub{},
	)
	fact, found, err := gate.PreflightAssetFacts(context.Background(), "clip-unbound")
	if err != nil || found {
		t.Fatalf("found=%v err=%v, want a plain catalog miss", found, err)
	}
	if fact.BindingOrphan {
		t.Fatalf("an unbound clip must not be marked as an orphan bridge: %+v", fact)
	}
}
