package finaljob

import (
	"testing"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
)

func TestFinalJobRenderLanguageTargetWinsBeforeLocalizedRenderExists(t *testing.T) {
	got, err := FinalJobRenderLanguage(contract.GenerateRequest{Languages: []contract.Language{"it"}, SourceLanguage: "en"}, &contract.GenerateResult{
		LocalizedRenders: []contract.LocalizedRenderResult{{Language: "en", SHA256: "valid-but-wrong-language"}},
	})
	if err != nil || got != "it" {
		t.Fatalf("language=%q err=%v; explicit target must be authoritative", got, err)
	}
}

func TestFinalJobRenderLanguageDoesNotUseUncertifiedCandidate(t *testing.T) {
	got, err := FinalJobRenderLanguage(contract.GenerateRequest{}, &contract.GenerateResult{
		LocalizedRenders: []contract.LocalizedRenderResult{{Language: "en", Status: "RENDERED", SHA256: "partial"}},
	})
	if err != nil || got != "" {
		t.Fatalf("language=%q err=%v; uncertified row must not select output language", got, err)
	}
}

func TestFinalJobRenderLanguageRejectsMultipleOutputTargets(t *testing.T) {
	_, err := FinalJobRenderLanguage(contract.GenerateRequest{Languages: []contract.Language{"it", "en"}}, nil)
	if err == nil {
		t.Fatal("multiple targets must be planned as separate final outputs")
	}
}
