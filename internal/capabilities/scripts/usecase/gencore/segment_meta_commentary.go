// Package usecase — segment_meta_commentary.go: the deterministic filter that
// keeps editorial instructions out of the narration.
//
// Ticket 53 (Saviano epilogue): the 18 epilogue source_text entries were
// imperative briefs ("Chiarisci che...", "Non collocare...", "Scrivi circa 150
// parole."). The small model followed them literally and echoed them as prose
// ("La narrazione deve rimanere ancorata...", "Non si deve mai lanciare un
// nuovo gancio..."). Two deterministic filters close the loop regardless of
// the payload author:
//
//   - source briefs lose instruction sentences before they reach the prompt;
//   - generated prose loses sentences that talk about the narration itself.
//
// The filters are conservative: they match instruction/meta scaffolding, never
// a declarative fact. A filtered draft still has to pass the word-budget
// validation, so removing a meta sentence can only trigger the bounded repair
// loop — it can never publish a short paragraph silently.
package gencore

import (
	"regexp"
	"strings"
	"unicode"
)

// sourceInstructionSentencePatterns match a sentence whose grammar addresses
// the writer. They are anchored on the directive verb (or a specific negative
// imperative) instead of the word "non", because "Non esiste alcun video..."
// is a fact, not an instruction.
var sourceInstructionSentencePatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)^\s*(scrivi|descrivi|chiarisci|spiega|presenta|ricostruisci|riassumi|elenca|attribuisci|distingui|evita|usa|mantieni|concentrati|riprendi|integra)\b`),
	regexp.MustCompile(`(?i)^\s*non\s+(inventare|aggiungere|attribuire|collocare|presentare|trasformare|riempire|lanciare|usare|ripetere|dimenticare|anticipare|svelare|sostituire)\b`),
	regexp.MustCompile(`(?i)\bscrivi\s+(?:circa\s+|almeno\s+)?\d+\s+parole\b`),
	regexp.MustCompile(`(?i)\b(?:la|il)\s+(?:narrazione|testo|racconto|video)\s+deve\b`),
	// Accented letters are not ASCII word characters, so a `\b` next to "è"
	// never matches in RE2. Anchor with whitespace instead.
	regexp.MustCompile(`(?i)(?:^|\s)è\s+(?:fondamentale|cruciale)(?:\s|$)`),
	regexp.MustCompile(`(?i)l['’]obiettivo\s+è(?:\s|$)`),
	regexp.MustCompile(`(?i)^\s*(write|describe|explain|present|reconstruct|summari[sz]e|list|attribute|distinguish|avoid|use|keep|focus)\b`),
	regexp.MustCompile(`(?i)^\s*(do not|don't|never)\b`),
	regexp.MustCompile(`(?i)\bclip description\b`),
	regexp.MustCompile(`(?i)\bwrite\s+(?:a|an|about)\b`),
}

// generatedMetaCommentaryPatterns match prose that talks about the script
// instead of the story. Each pattern keeps the noun attached to the modal or
// meta frame, so a factual "le ricostruzioni di Saviano" survives while the
// manual sentence "Le ricostruzioni devono basarsi su fatti accertati" is
// removed.
var generatedMetaCommentaryPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\bla\s+narrazione\s+(?:deve|resta|non\s+deve|è)\b`),
	regexp.MustCompile(`(?i)\ble\s+ricostruzioni\s+devono\b`),
	regexp.MustCompile(`(?i)\bnon\s+si\s+deve\s+mai\b`),
	regexp.MustCompile(`(?i)(?:^|\s)è\s+(?:fondamentale|cruciale)(?:\s|$)`),
	regexp.MustCompile(`(?i)\bcirca\s+\d+\s+parole\b`),
	regexp.MustCompile(`(?i)\bgancio\s+narrativo\b`),
	regexp.MustCompile(`(?i)l['’]obiettivo\s+(?:è|di\s+questa\s+chiusura)(?:\s|$)`),
	regexp.MustCompile(`(?i)\bquest[ao]\s+(?:testo|narrazione|paragrafo)\b`),
	regexp.MustCompile(`(?i)\bil\s+testo\s+(?:deve|resta|non\s+deve)\b`),
	regexp.MustCompile(`(?i)\bthe\s+narration\s+(?:must|should)\b`),
	regexp.MustCompile(`(?i)\bthis\s+(?:segment|narration)\s+(?:must|should)\b`),
	regexp.MustCompile(`(?i)\bdo\s+not\s+mention\s+(?:the\s+)?(?:instructions|prompt)\b`),
}

// stripSourceInstructionSentences removes directive sentences from a model
// -facing source brief. It is idempotent and returns the input unchanged when
// no sentence matches.
func stripSourceInstructionSentences(text string) string {
	return stripSentencesMatching(text, sourceInstructionSentencePatterns)
}

// stripGeneratedMetaCommentary removes meta-commentary sentences from a model
// draft before word-budget validation.
func stripGeneratedMetaCommentary(text string) string {
	return stripSentencesMatching(text, generatedMetaCommentaryPatterns)
}

// containsMetaCommentary reports whether a text still carries a meta sentence.
// It is the observation half used by the prompt/validation tests; the
// generation path removes the sentences instead of failing the whole job.
func containsMetaCommentary(text string) bool {
	for _, sentence := range splitMetaSentences(text) {
		if matchesAny(sentence, generatedMetaCommentaryPatterns) {
			return true
		}
	}
	return false
}

func stripSentencesMatching(text string, patterns []*regexp.Regexp) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	sentences := splitMetaSentences(text)
	kept := make([]string, 0, len(sentences))
	changed := false
	for _, sentence := range sentences {
		if strings.TrimSpace(sentence) == "" {
			continue
		}
		if matchesAny(sentence, patterns) {
			changed = true
			continue
		}
		kept = append(kept, sentence)
	}
	if !changed {
		return text
	}
	return strings.Join(strings.Fields(strings.Join(kept, " ")), " ")
}

func matchesAny(sentence string, patterns []*regexp.Regexp) bool {
	for _, pattern := range patterns {
		if pattern.MatchString(sentence) {
			return true
		}
	}
	return false
}

// splitMetaSentences splits on sentence-final punctuation followed by
// whitespace, keeping the punctuation and any closing quote. RE2 has no
// lookbehind, so the scan is explicit.
func splitMetaSentences(text string) []string {
	runes := []rune(strings.TrimSpace(text))
	if len(runes) == 0 {
		return nil
	}
	out := make([]string, 0, 8)
	start := 0
	for i := 0; i < len(runes); i++ {
		switch runes[i] {
		case '.', '!', '?':
		default:
			continue
		}
		j := i + 1
		for j < len(runes) && strings.ContainsRune("\"»”’)", runes[j]) {
			j++
		}
		if j < len(runes) && !unicode.IsSpace(runes[j]) {
			continue
		}
		out = append(out, strings.TrimSpace(string(runes[start:j])))
		start = j
		i = j - 1
	}
	if start < len(runes) {
		out = append(out, strings.TrimSpace(string(runes[start:])))
	}
	return out
}
