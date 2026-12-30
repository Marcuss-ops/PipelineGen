package phrases

import (
	"strings"
	"testing"
	"unicode/utf8"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

func TestClassifyPhrasePurposeBlocksEditorialInstructions(t *testing.T) {
	cases := []struct {
		text   string
		want   PhrasePurpose
		reason string
	}{
		{"Non dobbiamo inventare la cerimonia.", PhraseEditorialInstruction, "EDITORIAL_META"},
		{"In questo video mostriamo la sequenza.", PhraseMetaCommentary, "EDITORIAL_META"},
		{"We must show the caption in this episode.", PhraseEditorialInstruction, "EDITORIAL_META"},
		{"Maria De Filippi ha sposato Maurizio Costanzo nel 1995.", PhraseNarrativeFact, ""},
		{"«Non dobbiamo inventare nulla», ha detto lei.", PhraseQuote, ""},
		{"; una frase sospesa,", PhraseFragment, "READABILITY"},
		{"frammento in minuscolo", PhraseFragment, "UNGROUNDED_FRAGMENT"},
	}
	for _, tc := range cases {
		t.Run(tc.text, func(t *testing.T) {
			purpose, reason := ClassifyPhrasePurpose(tc.text)
			if purpose != tc.want || reason != tc.reason {
				t.Fatalf("got (%s,%q), want (%s,%q)", purpose, reason, tc.want, tc.reason)
			}
		})
	}
}

func TestCompleteGroundedPhrasePreservesQuoteForPurposeGate(t *testing.T) {
	text := "«Non dobbiamo inventare nulla», ha detto lei."
	start := strings.Index(text, "inventare nulla")
	span, ok := CompleteGroundedPhrase(text, scriptpkg.AnnotationSpan{
		StartRune: utf8.RuneCountInString(text[:start]),
		EndRune:   utf8.RuneCountInString(text[:start+len("inventare nulla")]),
	})
	if !ok {
		t.Fatal("CompleteGroundedPhrase rejected a quoted sentence")
	}
	if !strings.HasPrefix(span.Text, "«") {
		t.Fatalf("opening quote was stripped: %q", span.Text)
	}
	if purpose, reason := ClassifyPhrasePurpose(span.Text); purpose != PhraseQuote || reason != "" {
		t.Fatalf("quoted instruction classified as (%s,%q), want Quote", purpose, reason)
	}
}

func TestEditorialMarkersUseUnicodeWordBoundaries(t *testing.T) {
	if containsWholePhrase("préwe must", "we must") {
		t.Fatal("matched an English editorial marker inside a Unicode word")
	}
}
