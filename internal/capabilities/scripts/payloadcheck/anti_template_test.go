package payloadcheck

import (
	"fmt"
	"strings"
	"testing"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func antiTemplateEnvelope(texts []string) *scriptpkg.GenerationEnvelopeV2 {
	var segs []scriptpkg.ScriptSegment
	for i, text := range texts {
		segs = append(segs, scriptpkg.ScriptSegment{
			ID: fmt.Sprintf("c%02d", i+1), Topic: "beat", TargetWords: 120, SourceText: text,
		})
	}
	return &scriptpkg.GenerationEnvelopeV2{Items: []scriptpkg.GenerationItemV2{{
		ID: "anti-template", Model: "gemma4:e4b",
		ScriptParams: scriptpkg.ScriptSpec{Segments: segs},
	}}}
}

func TestSubmissionRejectsTemplateConnectorsAndUnclosedQuotes(t *testing.T) {
	var bad []string
	for i := 0; i < 10; i++ {
		bad = append(bad, "Nel capitolo 1, tratto da Rai, l'attenzione si concentra su Pavia.")
	}
	joined := strings.Join(SubmissionErrors(antiTemplateEnvelope(bad)), " | ")
	if !strings.Contains(joined, "template connector") {
		t.Fatalf("preflight accepted template density: %v", joined)
	}

	unclosed := []string{"Il tribunale ha respinto la richiesta: «E non è l'unica contestazione mossa."}
	joined = strings.Join(SubmissionErrors(antiTemplateEnvelope(unclosed)), " | ")
	if !strings.Contains(joined, "closing quotes") {
		t.Fatalf("preflight accepted an unclosed citation: %v", joined)
	}
}

func TestSubmissionAcceptsDistinctStoryBeats(t *testing.T) {
	clean := []string{
		"Il 23 dicembre il tribunale di Pavia ha respinto la richiesta di revisione.",
		"Secondo l'avvocato Mettica le carte del 2009 non erano state consegnate.",
		"La Cassazione ha fissato l'udienza per il 14 gennaio 2027.",
	}
	for _, finding := range SubmissionErrors(antiTemplateEnvelope(clean)) {
		if strings.Contains(finding, "template connector") || strings.Contains(finding, "closing quotes") {
			t.Fatalf("clean beats rejected: %v", finding)
		}
	}
}
