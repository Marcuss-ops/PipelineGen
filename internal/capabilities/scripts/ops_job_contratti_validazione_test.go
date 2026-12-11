package scriptgeneration

// ops_job_contratti_validazione_test.go pins the operator payload used to
// validate the 2026-12-06 contracts. It is the offline half of the validation:
// the payload must stay inside its own declared total-word and duration windows,
// carry one verbatim segment without duration_ms, and name its stock pool by
// folder only (no stock_pool_slot flag). A production run adds the server-side
// checks; this test catches a payload edit that would only fail after a submit.

import (
	"os"
	"path/filepath"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	"github.com/Marcuss-ops/PipelineGen/pkg/textutil"
)

const contrattiValidazionePayload = "../../../ops/jobs/contratti-validazione-20261206/payload.generate.json"

func TestContrattiValidazionePayloadHonoursNewContracts(t *testing.T) {
	raw, err := os.ReadFile(filepath.Clean(contrattiValidazionePayload))
	if err != nil {
		t.Fatalf("read validation payload: %v", err)
	}
	env, err := scriptpkg.DecodeGenerationEnvelopeStrict(raw)
	if err != nil {
		t.Fatalf("validation payload must decode strictly: %v", err)
	}
	if env.Version != 3 {
		t.Fatalf("payload version = %d, want the canonical 3", env.Version)
	}
	if len(env.Items) != 1 {
		t.Fatalf("payload items = %d, want 1", len(env.Items))
	}
	item := env.Items[0]
	spec := item.ScriptParams

	// Ticket 07: the declared range must contain the estimator's own result.
	estimate := EstimateRequestDurationForLanguage(spec, item.Intro, item.Outro, item.Output.TTSRate, "")
	if spec.MinDurationMS <= 0 || spec.MaxDurationMS <= 0 {
		t.Fatalf("duration contract missing: min=%d max=%d", spec.MinDurationMS, spec.MaxDurationMS)
	}
	if !estimate.WithinRange() {
		t.Fatalf("estimated %dms outside the declared [%d,%d]ms range (contributors %+v)",
			estimate.EstimatedMS, spec.MinDurationMS, spec.MaxDurationMS, estimate.Contributors)
	}

	// Ticket 06: the explicit total window must contain the narration it sums.
	if spec.MinTotalWords <= 0 || spec.MaxTotalWords <= 0 {
		t.Fatalf("total-word contract missing: min=%d max=%d", spec.MinTotalWords, spec.MaxTotalWords)
	}
	total := 0
	verbatimWithoutDuration := 0
	for _, segment := range spec.Segments {
		words := textutil.CountWords(segment.SourceText)
		total += words
		if segment.MaxWords > 0 && words > segment.MaxWords {
			t.Fatalf("%s has %d words, above its max_words=%d", segment.ID, words, segment.MaxWords)
		}
		if segment.DurationMS <= 0 {
			if !spec.SourceTextVerbatim {
				t.Fatalf("%s omits duration_ms but the script is not verbatim", segment.ID)
			}
			verbatimWithoutDuration++
		}
	}
	if total < spec.MinTotalWords || total > spec.MaxTotalWords {
		t.Fatalf("narration has %d words, outside the declared [%d,%d] window",
			total, spec.MinTotalWords, spec.MaxTotalWords)
	}
	// Ticket 11: at least one verbatim scene must exercise the estimated window.
	if verbatimWithoutDuration == 0 {
		t.Fatal("payload must keep a verbatim segment without duration_ms")
	}

	// Ticket 12: a folder-only binding is a pool without the explicit flag.
	pools := 0
	for _, binding := range item.Output.StockBindings {
		if binding.AssetID != "" || binding.FolderID == "" {
			continue
		}
		if !binding.IsPool() {
			t.Fatalf("folder-only binding for %q was not inferred as a pool", binding.SegmentID)
		}
		pools++
	}
	if pools == 0 {
		t.Fatal("payload must keep a folder-only stock binding")
	}
}
