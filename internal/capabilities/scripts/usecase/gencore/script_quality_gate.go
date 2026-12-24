package gencore

import (
	"regexp"
	"strings"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// policySentencePatterns is the deterministic half of QT-02: it matches
// sentences that narrate the editorial policy (how claims, evidence, sources
// or charges should be handled) instead of telling the story. A sentence that
// matches one of these is not publishable narration: the caller strips it
// (segmentCandidateDraft) and the meta-ratio gate rejects a draft that is
// mostly policy.
var policySentencePatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\b(?:charge|allegation|report|arrest|booking|bond|verdict|conviction)\s+is\s+(?:not|never)\s+a\s+(?:verdict|conviction|fact|finding)\b`),
	regexp.MustCompile(`(?i)\b(?:attribute|distinguish|separate)\s+(?:each|every|the)\s+(?:claim|allegation|fact|opinion|interpretation)\b`),
	regexp.MustCompile(`(?i)\b(?:va|deve essere)\s+(?:mantenut[ao]|attribuit[ao])\b`),
	regexp.MustCompile(`(?i)\b(?:la narrazione|il testo|il racconto|the narration|the script|this segment)\s+(?:deve|must|should)\b`),
	regexp.MustCompile(`(?i)\b(?:fonti|evidence|sources)\s+(?:primaria|primarie|disponibili|available)\b`),
}

// maxMetaCommentaryRatio is the fraction of words a draft may spend on
// editorial policy before it is treated as an unpublishable meta paragraph.
const maxMetaCommentaryRatio = 0.20

// metaCommentaryRatio returns the fraction of words that belong to sentences
// flagged as editorial policy/meta-commentary. Empty text scores 0.
func metaCommentaryRatio(text string) float64 {
	total := len(strings.Fields(text))
	if total == 0 {
		return 0
	}
	var metaWords int
	for _, sentence := range splitMetaSentences(text) {
		if matchesAny(sentence, generatedMetaCommentaryPatterns) || matchesAny(sentence, policySentencePatterns) {
			metaWords += len(strings.Fields(sentence))
		}
	}
	return float64(metaWords) / float64(total)
}

// tooMuchMeta reports whether a draft still reads like editorial policy.
func tooMuchMeta(text string) bool { return metaCommentaryRatio(text) > maxMetaCommentaryRatio }

// maxRepeatedSentenceRatio is the fraction of verbatim-repeated sentences a
// draft may contain. Healthy narration scores 0; a padded epilogue repeats
// whole blocks and lands well above this bound.
const maxRepeatedSentenceRatio = 0.10

// repeatedSentenceRatio returns the fraction of sentences that repeat an
// earlier sentence verbatim (case/space-insensitive).
func repeatedSentenceRatio(text string) float64 {
	sentences := splitMetaSentences(text)
	if len(sentences) == 0 {
		return 0
	}
	seen := make(map[string]struct{}, len(sentences))
	var dup int
	for _, s := range sentences {
		key := strings.Join(strings.Fields(strings.ToLower(s)), " ")
		if len(key) < 25 {
			continue
		}
		if _, ok := seen[key]; ok {
			dup++
			continue
		}
		seen[key] = struct{}{}
	}
	return float64(dup) / float64(len(sentences))
}

// tooMuchRepetition reports whether a draft repeats itself like padded
// boilerplate.
func tooMuchRepetition(text string) bool {
	return repeatedSentenceRatio(text) > maxRepeatedSentenceRatio
}

// repeatedSentenceInSegment returns the first sentence (>= 40 chars) repeated
// inside one source_text, or "" when the text is clean. It catches the
// `epilogue_add * 2` style padding before the payload reaches the model.
func repeatedSentenceInSegment(text string) string {
	seen := make(map[string]struct{})
	for _, raw := range splitMetaSentences(text) {
		key := strings.Join(strings.Fields(strings.ToLower(raw)), " ")
		if len(key) < 40 {
			continue
		}
		if _, ok := seen[key]; ok {
			return strings.TrimSpace(raw)
		}
		seen[key] = struct{}{}
	}
	return ""
}

// duplicatedSourceSentence returns the first sentence longer than 50 chars that
// appears verbatim in at least minSegments segment source_texts. A sentence
// shared by many segments is almost always padding boilerplate, not content.
func duplicatedSourceSentence(segments []scriptpkg.ScriptSegment, minSegments int) string {
	counts := make(map[string]int)
	first := make(map[string]string)
	for _, seg := range segments {
		seen := make(map[string]struct{})
		for _, raw := range splitMetaSentences(seg.SourceText) {
			key := strings.Join(strings.Fields(strings.ToLower(raw)), " ")
			if len(key) < 50 {
				continue
			}
			if _, dup := seen[key]; dup {
				continue
			}
			seen[key] = struct{}{}
			counts[key]++
			if _, ok := first[key]; !ok {
				first[key] = strings.TrimSpace(raw)
			}
		}
	}
	for key, n := range counts {
		if n >= minSegments {
			return first[key]
		}
	}
	return ""
}
