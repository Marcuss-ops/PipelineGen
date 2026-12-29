package script

import (
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// LEAN-01: a missing catalog row and a registered-but-unreadable asset are
// different failures. A retry bot must be able to branch on the code.
// LEAN-06: an approved binding whose asset row disappeared is a bridge
// failure, not a missing catalog entry. The two codes drive different repairs.
func TestPreflightDistinguishesOrphanBridgeBinding(t *testing.T) {
	req := scriptpkg.ClipRequirement{ClipID: "clip-lean-06"}
	orphan := preflightAssetCheckWithFactErr(req, AssetPreflightFact{
		ClipID: req.ClipID, BindingOrphan: true,
	}, false, nil)
	if len(orphan.Problems) != 1 || !strings.Contains(orphan.Problems[0], "BRIDGE_ASSET_UNRESOLVED") {
		t.Fatalf("orphan binding problems = %v, want BRIDGE_ASSET_UNRESOLVED", orphan.Problems)
	}
	if strings.Contains(orphan.Problems[0], "ASSET_NOT_REGISTERED") {
		t.Fatalf("orphan bridge must not be reported as an unbound asset: %v", orphan.Problems)
	}

	valid := preflightAssetCheckWithFactErr(req, AssetPreflightFact{
		ClipID: "clip-lean-06", MediaType: "video", LifecycleState: "ACTIVE", AssetState: "READY", DurationMS: 4000,
	}, true, nil)
	if strings.Contains(strings.Join(valid.Problems, " "), "BRIDGE_ASSET_UNRESOLVED") {
		t.Fatalf("a resolvable binding must not emit the bridge code: %v", valid.Problems)
	}
}

func TestPreflightDistinguishesUnregisteredFromUnreadable(t *testing.T) {
	req := scriptpkg.ClipRequirement{ClipID: "clip-lean-01"}

	missing := preflightAssetCheckWithFactErr(req, AssetPreflightFact{}, false, nil)
	if len(missing.Problems) != 1 || !strings.Contains(missing.Problems[0], "ASSET_NOT_REGISTERED") {
		t.Fatalf("missing row problems = %v, want ASSET_NOT_REGISTERED", missing.Problems)
	}

	unreadable := preflightAssetCheckWithFactErr(req, AssetPreflightFact{
		ClipID:         req.ClipID,
		MediaType:      "video",
		LifecycleState: "MISSING",
	}, true, nil)
	if len(unreadable.Problems) != 1 || !strings.Contains(unreadable.Problems[0], "ASSET_UNREADABLE") {
		t.Fatalf("unreadable row problems = %v, want ASSET_UNREADABLE", unreadable.Problems)
	}
	if strings.Contains(unreadable.Problems[0], "ASSET_NOT_REGISTERED") {
		t.Fatalf("unreadable row must not be reported as unregistered: %v", unreadable.Problems)
	}
}
