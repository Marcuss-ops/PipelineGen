package scriptpreflight

import (
	"context"
	"errors"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/platform/veloxsocial"
)

type fakePublishingCatalog struct {
	channel veloxsocial.Channel
	err     error
}

func (f fakePublishingCatalog) ResolveChannel(_ context.Context, _ int64, _, _ string) (veloxsocial.Channel, error) {
	return f.channel, f.err
}

// The gate only projects the catalog row: a block travels as a fact (so the
// preflight can warn) and an unresolvable selection travels as the error the
// handoff would have refused with.
func TestScriptPublishingPreflightGateProjectsTheCatalogRow(t *testing.T) {
	gate := NewScriptPublishingPreflightGate(fakePublishingCatalog{channel: veloxsocial.Channel{
		DestinationID: "instaedit_extdst_storie",
		ChannelName:   "Storie Italiane",
		Status:        "active",
		BlockReason:   "quota exhausted",
	}})
	fact, err := gate.PreflightPublishingTarget(context.Background(), 5, "youtube", "Storie Italiane")
	if err != nil {
		t.Fatal(err)
	}
	if fact.Publishable || fact.BlockReason != "quota exhausted" || fact.DestinationID != "instaedit_extdst_storie" {
		t.Fatalf("fact = %+v, want the blocked destination and its reason", fact)
	}
}

func TestScriptPublishingPreflightGateKeepsTheResolutionError(t *testing.T) {
	want := errors.New("channel is not in the Master social catalog")
	gate := NewScriptPublishingPreflightGate(fakePublishingCatalog{err: want})
	if _, err := gate.PreflightPublishingTarget(context.Background(), 5, "youtube", "Storie Italiane"); !errors.Is(err, want) {
		t.Fatalf("err = %v, want the catalog's error", err)
	}
}

func TestScriptPublishingPreflightGateIsNilWithoutACatalog(t *testing.T) {
	if gate := NewScriptPublishingPreflightGate(nil); gate != nil {
		t.Fatalf("gate = %v, want nil so the route reports named targets as unverified", gate)
	}
}
