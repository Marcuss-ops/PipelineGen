package localization

import (
	"strings"
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/framegate"
)

// TestRenderReuseKeyCrossRun pins VS-04: the persistent cache key is a visual
// identity, so two episodes that use the same bytes under different run/scene
// and overlay revision must address the SAME cache entry.
func TestRenderReuseKeyCrossRun(t *testing.T) {
	ass := &SubtitleAsset{SHA256: strings.Repeat("b", 64)}
	a := basePlan()
	b := basePlan()
	a.JobID, a.SceneID = "job-01", "scene-01"
	b.JobID, b.SceneID = "job-02", "scene-08"
	receipt := func(scene, revision string) *framegate.Receipt {
		return &framegate.Receipt{
			Version: framegate.ReceiptVersion, Gate: "gate2", PlanRevision: revision,
			PlanSHA256: strings.Repeat("f", 64),
			Scenes: []framegate.SceneReceipt{{
				SceneID: scene, ClipID: "clip-1", SourceSHA256: strings.Repeat("c", 64),
				SourceInMS: 0, SourceOutMS: 10000, StartFrame: 0, EndFrame: 240,
				RequestedFrames: 240, FPSNum: 24, FPSDen: 1, CertificateMS: 10000,
			}},
		}
	}
	a.FrameGateReceipt = receipt("scene-01", "run-01:scene-01:clip-1")
	b.FrameGateReceipt = receipt("scene-08", "run-02:scene-08:clip-1")
	a.Fingerprint = Fingerprint(a)
	b.Fingerprint = Fingerprint(b)

	if a.Fingerprint != b.Fingerprint {
		t.Fatalf("FrameGate certification identity leaked into the visual identity: %q vs %q", a.Fingerprint, b.Fingerprint)
	}
	if RenderReuseKey(a, ass) != RenderReuseKey(b, ass) {
		t.Fatal("the cross-run cache key must be identical for equivalent bytes")
	}
	other := *ass
	other.SHA256 = strings.Repeat("d", 64)
	if RenderReuseKey(a, &other) == RenderReuseKey(a, ass) {
		t.Fatal("a different ASS must still change the cache key")
	}
}
