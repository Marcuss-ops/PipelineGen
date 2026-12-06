// Package usecase — segment_text_trim.go: the deterministic overshoot
// correction for explicit max_words budgets.
//
// A small local model asked for 15–35 words answers with 50–62 and repeats the
// same length on every repair (2026-12-06, ticket 01). The repair prompt alone
// cannot guarantee the bound, so an over-max draft is trimmed here before it is
// validated: only complete sentences are dropped, never a required fact, and a
// draft whose anchors cannot survive the trim is left untouched so the bounded
// repair ladder still runs.
package gencore

import (
	"strings"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// trimSegmentTextToMax cuts text down to at most max words.
//
// The second return value reports whether text changed. A false with unchanged
// text means the trim was impossible without losing a required fact; the
// caller keeps the original draft and lets validation/repair handle it.
func trimSegmentTextToMax(text string, max int, anchors []string) (string, bool) {
	text = strings.TrimSpace(text)
	if max <= 0 || text == "" || scriptpkg.WordCount(text) <= max {
		return text, false
	}

	// Prefer sentence boundaries: dropping a trailing sentence keeps the
	// remaining prose grammatical. Keep the longest leading sentence run that
	// fits, then require every anchor to still be present.
	sentences := splitSentences(text)
	if len(sentences) > 1 {
		var b strings.Builder
		words := 0
		for _, sentence := range sentences {
			count := scriptpkg.WordCount(sentence)
			if words+count > max {
				break
			}
			if b.Len() > 0 {
				b.WriteByte(' ')
			}
			b.WriteString(sentence)
			words += count
		}
		candidate := strings.TrimSpace(b.String())
		if candidate != "" && len(scriptpkg.MissingRequiredFacts(candidate, anchors)) == 0 {
			return candidate, true
		}
	}

	// One sentence longer than the whole budget: cut at a word boundary and
	// close the sentence. This is the last deterministic option; a required
	// fact in the dropped tail refuses the trim.
	words := strings.Fields(text)
	if len(words) <= max {
		return text, false
	}
	candidate := strings.Join(words[:max], " ")
	candidate = strings.TrimRight(candidate, " ,;:—-")
	if !strings.HasSuffix(candidate, ".") && !strings.HasSuffix(candidate, "!") && !strings.HasSuffix(candidate, "?") {
		candidate += "."
	}
	if scriptpkg.WordCount(candidate) > max {
		return text, false
	}
	if len(scriptpkg.MissingRequiredFacts(candidate, anchors)) > 0 {
		return text, false
	}
	return candidate, true
}

// splitSentences splits on terminal punctuation followed by whitespace. The
// punctuation stays on the sentence so joining keeps the original marks.
func splitSentences(text string) []string {
	fields := strings.Fields(text)
	if len(fields) == 0 {
		return nil
	}
	out := make([]string, 0, 4)
	var current []string
	for _, word := range fields {
		current = append(current, word)
		if endsSentence(word) {
			out = append(out, strings.Join(current, " "))
			current = nil
		}
	}
	if len(current) > 0 {
		out = append(out, strings.Join(current, " "))
	}
	return out
}

func endsSentence(word string) bool {
	return strings.HasSuffix(word, ".") || strings.HasSuffix(word, "!") || strings.HasSuffix(word, "?")
}
