package script

import (
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// LEAN-01: a missing catalog row and a registered-but-unreadable asset are
// different failures. A retry bot must be able to branch on the code.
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
