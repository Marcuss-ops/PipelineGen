package finaljob

import (
	"strings"
	"testing"

	kernelmedia "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
)

func laneTestSource(identity string) map[string]any {
	delivery := kernelmedia.DefaultAssemblyMediaContract()
	return map[string]any{
		"asset_id":             "asset-1",
		"profile_id":           kernelmedia.AssemblyMediaContractID,
		"copy_eligible":        true,
		"first_frame_keyframe": true,
		"closed_gop":           true,
		"extradata_sha256":     identity,
		"frame_count":          int64(480),
		"width":                int64(delivery.Width),
		"height":               int64(delivery.Height),
		"fps_num":              int64(delivery.FPS.Num),
		"fps_den":              int64(delivery.FPS.Den),
		"audio_streams":        int64(0),
		"time_base":            "1/90000",
	}
}

func laneTestWork(identity string, sources ...map[string]any) []finalJobSegmentWork {
	work := make([]finalJobSegmentWork, 0, len(sources))
	for index, source := range sources {
		work = append(work, finalJobSegmentWork{
			index:  index,
			source: source,
			request: FinalJobVideoSegmentRequest{
				SegmentID:        "segment-000" + string(rune('0'+index)),
				SourceInUS:       0,
				FrameCount:       48,
				TimelineSHA256:   strings.Repeat("b", 64),
				TimelineRevision: 1,
				ExtradataSHA256:  identity,
			},
		})
	}
	return work
}

// A plan whose certified metadata already rules out a packet copy must be
// prepared in the canonical lane from the start: the whole-handoff fallback
// would otherwise produce bytes and then throw them away.
func TestFinalJobEarlyLaneIdentityRejectsANonCopyableWindow(t *testing.T) {
	const identity = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	good := laneTestSource(identity)
	bad := laneTestSource(identity)
	bad["closed_gop"] = false

	if got := finalJobEarlyLaneIdentity(laneTestWork(identity, good), identity); got != identity {
		t.Fatalf("identity = %q, want the negotiated %q", got, identity)
	}
	if got := finalJobEarlyLaneIdentity(laneTestWork(identity, good, bad), identity); got != "" {
		t.Fatalf("identity = %q, want the canonical lane (empty) when one window is not copyable", got)
	}
}

// The canonical lane is already the cheapest answer: the predicate must not
// reject a plan merely because its certificate does not describe a copy lane.
func TestFinalJobEarlyLaneIdentityKeepsTheCanonicalLaneWithoutProbingMetadata(t *testing.T) {
	canonical := kernelmedia.CanonicalVideoExtradataSHA256
	bad := laneTestSource(canonical)
	bad["closed_gop"] = false

	if got := finalJobEarlyLaneIdentity(laneTestWork(canonical, bad), canonical); got != canonical {
		t.Fatalf("identity = %q, want the canonical identity unchanged", got)
	}
	if got := finalJobEarlyLaneIdentity(laneTestWork("", bad), ""); got != "" {
		t.Fatalf("identity = %q, want empty unchanged", got)
	}
}

// An empty work set cannot veto the negotiated lane; even an empty plan is a
// valid handoff for a plan with only stock or audio.
func TestFinalJobEarlyLaneIdentityWithNoWork(t *testing.T) {
	const identity = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	if got := finalJobEarlyLaneIdentity(nil, identity); got != identity {
		t.Fatalf("identity = %q, want %q for an empty work set", got, identity)
	}
}
