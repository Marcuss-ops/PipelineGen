package script

import (
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// SG-31: final_video without an Object Store must fail preflight, before
// any LLM/TTS/render spend — otherwise intermediates leak to Drive and
// certified clips are rejected downstream for a missing DriveFileID.
func TestCollectFinalVideoObjectStoreGate(t *testing.T) {
	finalEnv := &scriptpkg.GenerationEnvelopeV2{FinalJob: true}
	sceneEnv := &scriptpkg.GenerationEnvelopeV2{}

	t.Run("final_video without objectstore is refused", func(t *testing.T) {
		t.Setenv("OBJECTSTORE_PUBLIC_URL", "")
		report := &preflightReport{}
		collectFinalVideoObjectStoreGate(finalEnv, report)
		if len(report.Errors) != 1 || !strings.Contains(report.Errors[0], "OBJECTSTORE_NOT_CONFIGURED") {
			t.Fatalf("errors = %v, want one OBJECTSTORE_NOT_CONFIGURED", report.Errors)
		}
	})
	t.Run("final_video with objectstore passes", func(t *testing.T) {
		t.Setenv("OBJECTSTORE_PUBLIC_URL", "https://objects.example.test")
		report := &preflightReport{}
		collectFinalVideoObjectStoreGate(finalEnv, report)
		if len(report.Errors) != 0 {
			t.Fatalf("errors = %v, want none", report.Errors)
		}
	})
	t.Run("non-final payloads are unaffected", func(t *testing.T) {
		t.Setenv("OBJECTSTORE_PUBLIC_URL", "")
		report := &preflightReport{}
		collectFinalVideoObjectStoreGate(sceneEnv, report)
		collectFinalVideoObjectStoreGate(nil, report)
		collectFinalVideoObjectStoreGate(finalEnv, nil)
		if len(report.Errors) != 0 {
			t.Fatalf("errors = %v, want none", report.Errors)
		}
	})
}
