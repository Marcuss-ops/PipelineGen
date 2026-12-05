package scriptgeneration

import (
	"context"
	"encoding/json"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// The payload's compute opt-out must travel envelope → request, and omission
// must keep the certified editorial behaviour (the batch runs).
func TestBuildGenerateRequestCarriesDisableEditorialEnrichment(t *testing.T) {
	var env scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(`{"version":2,"items":[{"title":"lean","language":"it","source":{"type":"text","topic":"topic"},"disable_editorial_enrichment":true}]}`), &env); err != nil {
		t.Fatal(err)
	}
	if !env.Items[0].DisableEditorialEnrichment {
		t.Fatal("envelope did not decode disable_editorial_enrichment")
	}
	request, err := BuildGenerateRequest(&env, "editorial-enrichment-off-key")
	if err != nil {
		t.Fatal(err)
	}
	if !request.DisableEditorialEnrichment {
		t.Fatal("request lost disable_editorial_enrichment")
	}
	if request.DisableEditorialOverlays {
		t.Fatal("the compute opt-out must not imply the projection switch")
	}

	var plain scriptpkg.GenerationEnvelopeV2
	if err := json.Unmarshal([]byte(`{"version":2,"items":[{"title":"normal","language":"it","source":{"type":"text","topic":"topic"}}]}`), &plain); err != nil {
		t.Fatal(err)
	}
	plainRequest, err := BuildGenerateRequest(&plain, "editorial-enrichment-default-key")
	if err != nil {
		t.Fatal(err)
	}
	if plainRequest.DisableEditorialEnrichment {
		t.Fatal("editorial enrichment must stay enabled by default")
	}
}

// The opt-out is not limited to verbatim sources: a run that declared it does
// not need the batch never pays it, while an omitted flag keeps the batch for
// every non-verbatim run.
func TestShouldComputeEditorialEnrichmentHonorsThePayloadComputeOptOut(t *testing.T) {
	tests := []struct {
		name     string
		verbatim bool
		disabled bool
		want     bool
	}{
		{name: "non-verbatim default", want: true},
		{name: "non-verbatim with the payload opt-out", disabled: true, want: false},
		{name: "verbatim with the payload opt-out", verbatim: true, disabled: true, want: false},
		{name: "short verbatim without the opt-out", verbatim: true, want: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := GenerateRequest{DisableEditorialEnrichment: tc.disabled}
			req.ScriptParams.SourceTextVerbatim = tc.verbatim
			if got := shouldComputeEditorialEnrichment(req, "Il pubblico urla. Tyson è tornato."); got != tc.want {
				t.Fatalf("shouldComputeEditorialEnrichment = %v, want %v", got, tc.want)
			}
		})
	}
}

// The opt-out must remove the Rust call itself, not just its products: the
// 42-189 s/run saved by ticket 03 is the whole point. The skip still seals the
// certified empty editorial section the plan schema requires.
func TestComputePhraseImpactEnrichmentSkipsTheBatchWhenThePayloadDisablesIt(t *testing.T) {
	combined := &stubCombinedSemanticAnalyzer{}
	runner := &Runner{}
	runner.SetSceneSemanticAnalyzer(combined)

	req := defaultTestRequest()
	req.DisableEditorialEnrichment = true
	scenes := []Scene{{
		ID:   "scene-0",
		Text: map[Language]string{"en": "Il pubblico urla."},
	}}

	out, err := runner.computePhraseImpactEnrichment(context.Background(), "Il pubblico urla.", scenes, req)
	if err != nil {
		t.Fatalf("computePhraseImpactEnrichment: %v", err)
	}
	if combined.calls != 0 {
		t.Fatalf("Rust batch calls = %d, want 0 when the payload disables enrichment", combined.calls)
	}
	if len(out.highlights) != 0 {
		t.Fatalf("highlights = %d, want none without the batch", len(out.highlights))
	}
	if out.productionPlan != nil {
		t.Fatal("a plan without the batch would let the semantic search batch run against no units")
	}
	if out.editorial == nil || !out.editorial.Certified {
		t.Fatal("the skip must still seal the certified empty editorial section")
	}

	// Control: the same run without the opt-out pays the batch exactly once.
	req.DisableEditorialEnrichment = false
	if _, err := runner.computePhraseImpactEnrichment(context.Background(), "Il pubblico urla.", scenes, req); err != nil {
		t.Fatalf("control computePhraseImpactEnrichment: %v", err)
	}
	if combined.calls != 1 {
		t.Fatalf("Rust batch calls = %d, want 1 without the opt-out", combined.calls)
	}
}
