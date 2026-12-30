package phrases

// phrase_purpose.go is the typed editorial admission of a phrase before it
// can become a visible overlay. A metaproductive instruction or a dangling
// fragment may be perfectly correct as narration but must not be promoted to
// a card; a quoted line spoken by a subject stays admissible (R61-04).

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

type PhrasePurpose string

const (
	PhraseNarrativeFact        PhrasePurpose = "NarrativeFact"
	PhraseQuote                PhrasePurpose = "Quote"
	PhraseEditorialInstruction PhrasePurpose = "EditorialInstruction"
	PhraseMetaCommentary       PhrasePurpose = "MetaCommentary"
	PhraseFragment             PhrasePurpose = "Fragment"
	PhraseAmbiguous            PhrasePurpose = "Ambiguous"
)

const maxVisiblePhraseWords = 24

// editorialMarkers are directive verbs and production vocabulary across the
// languages this pipeline produces. They are matched as whole words, not as a
// single global blacklist: a quote introduced by "he said" keeps the quoted
// clause and loses only the attribution marker.
var editorialMarkers = []string{
	"non dobbiamo", "dobbiamo inventare", "non inventare", "la sequenza", "la didascalia",
	"il sottotitolo", "il montaggio", "la regia", "nel video", "in questo video", "in questo episodio",
	"mostra", "mostriamo", "inquadra", "inquadriamo", "sottolinea", "evidenzia", "titolare",
	"da mostrare", "da inserire", "come da", "si noti", "importante ricordare",
	"we must", "we should", "do not invent", "in this video", "in this episode", "show the",
	"let us show", "the caption", "the subtitle", "the sequence", "as requested",
	"no debemos", "en este vídeo", "la secuencia", "el subtítulo",
	"il ne faut pas", "dans cette vidéo", "la séquence", "le sous-titre",
}

// ClassifyPhrasePurpose returns the purpose and a stable rejection reason for
// non-admissible surfaces. Empty reason means the phrase may be admitted when
// it is also source-grounded and readable.
func ClassifyPhrasePurpose(text string) (PhrasePurpose, string) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return PhraseAmbiguous, "UNGROUNDED_FRAGMENT"
	}
	lower := strings.ToLower(trimmed)
	quoted := strings.HasPrefix(trimmed, "\"") || strings.HasPrefix(trimmed, "“") || strings.HasPrefix(trimmed, "«") || strings.HasPrefix(trimmed, "\"")
	for _, marker := range editorialMarkers {
		if !containsWholePhrase(lower, marker) {
			continue
		}
		if quoted {
			return PhraseQuote, ""
		}
		if strings.Contains(marker, "dobbiamo") || strings.Contains(marker, "must") || strings.Contains(marker, "should") || strings.Contains(marker, "debemos") {
			return PhraseEditorialInstruction, "EDITORIAL_META"
		}
		return PhraseMetaCommentary, "EDITORIAL_META"
	}
	words := strings.Fields(trimmed)
	if len(words) == 0 || len(words) > maxVisiblePhraseWords {
		return PhraseFragment, "READABILITY"
	}
	if strings.ContainsAny(trimmed, ";:") || strings.HasSuffix(trimmed, ",") {
		return PhraseFragment, "READABILITY"
	}
	first, _ := utf8.DecodeRuneInString(trimmed)
	if !unicode.IsUpper(first) && !unicode.IsDigit(first) && !quoted {
		return PhraseFragment, "UNGROUNDED_FRAGMENT"
	}
	if quoted {
		return PhraseQuote, ""
	}
	return PhraseNarrativeFact, ""
}

// AdmissibleVisiblePhrase is the single predicate every projection uses.
func AdmissibleVisiblePhrase(text string) bool {
	_, reason := ClassifyPhrasePurpose(text)
	return reason == ""
}

func containsWholePhrase(haystack, needle string) bool {
	for offset := 0; offset+len(needle) <= len(haystack); offset++ {
		if haystack[offset:offset+len(needle)] != needle {
			continue
		}
		before := offset == 0
		if !before {
			previous, _ := utf8.DecodeLastRuneInString(haystack[:offset])
			before = !unicode.IsLetter(previous) && !unicode.IsDigit(previous)
		}
		after := offset+len(needle) == len(haystack)
		if !after {
			next, _ := utf8.DecodeRuneInString(haystack[offset+len(needle):])
			after = !unicode.IsLetter(next) && !unicode.IsDigit(next)
		}
		if before && after {
			return true
		}
	}
	return false
}
