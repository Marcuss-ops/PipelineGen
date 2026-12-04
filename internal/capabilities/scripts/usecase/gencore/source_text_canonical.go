package gencore

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MinEvidenceTranscriptWords is the floor below which a clip transcript is not
// admissible as model evidence. A transcript shorter than this cannot carry a
// verifiable claim: on the De Gennaro corpus, 4-second fragments produced
// "Michela Greco, capocommissione." and "Lo sarò ricco buono, toduccio il
// caiglione.", which the model then restated as facts. Such transcripts are
// omitted from the prompt instead of being offered as citable evidence; the
// segment brief and the clip description remain the grounding for the scene.
const MinEvidenceTranscriptWords = 10

// ErrNonCanonicalSourceText marks a source text that must not reach the model.
// Callers match it with errors.Is to distinguish a bad editorial input from a
// provider or validation failure.
var ErrNonCanonicalSourceText = errors.New("gencore: non-canonical source text")

// SourceTextIssue describes the first structural defect found in a source
// text. Reason is a stable machine token (safe for logs and tests); Detail
// names the offending marker or token.
type SourceTextIssue struct {
	Reason string
	Detail string
}

func (i *SourceTextIssue) Error() string {
	if i == nil {
		return ""
	}
	if i.Detail == "" {
		return i.Reason
	}
	return i.Reason + ": " + i.Detail
}

// Is lets errors.Is(issue, ErrNonCanonicalSourceText) hold for an issue value.
func (i *SourceTextIssue) Is(target error) bool {
	return target == ErrNonCanonicalSourceText
}

// mojibakeMarkers are the byte sequences a UTF-8 text picks up when it was
// decoded as Latin-1 somewhere upstream ("PerchÃ©" instead of "Perché").
var mojibakeMarkers = []string{"Ã", "â€™", "â€œ", "â€", "Â "}

// placeholderMarkers are template artifacts that must never be read as facts.
var placeholderMarkers = []string{"{{", "}}", "${", "[clip_id", "<clip_id", "lorem ipsum", "todo:", "fixme"}

// promptMarkers are role/control tokens: source text that starts a line with
// one of them is prompt material, not evidence.
var promptMarkers = []string{"system:", "assistant:", "developer:", "###", "<|im_start|>", "<|im_end|>"}

// InspectSourceText returns the first structural defect that makes text
// unusable as model-facing source, or nil when it is canonical enough to
// inject. It answers structural questions only (encoding, template leftovers,
// prompt control tokens, degenerate repetition); it cannot decide whether a
// plausible-looking sentence is factually true — that is the job of the
// editorial brief and of the curated text tracks.
func InspectSourceText(text string) *SourceTextIssue {
	if text == "" {
		return nil
	}
	if !utf8.ValidString(text) {
		return &SourceTextIssue{Reason: "invalid_utf8"}
	}
	if strings.ContainsRune(text, utf8.RuneError) {
		return &SourceTextIssue{Reason: "encoding_damage", Detail: "replacement character"}
	}
	hasContent := false
	for _, r := range text {
		switch r {
		case '\n', '\r', '\t':
			continue
		}
		if r < 0x20 || r == 0x7f {
			return &SourceTextIssue{Reason: "control_character", Detail: fmt.Sprintf("U+%04X", r)}
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			hasContent = true
		}
	}
	if !hasContent {
		return &SourceTextIssue{Reason: "no_content"}
	}
	for _, marker := range mojibakeMarkers {
		if strings.Contains(text, marker) {
			return &SourceTextIssue{Reason: "mojibake", Detail: marker}
		}
	}
	lower := strings.ToLower(text)
	for _, marker := range placeholderMarkers {
		if strings.Contains(lower, marker) {
			return &SourceTextIssue{Reason: "unresolved_placeholder", Detail: marker}
		}
	}
	for _, line := range strings.Split(lower, "\n") {
		trimmed := strings.TrimSpace(line)
		for _, marker := range promptMarkers {
			if strings.HasPrefix(trimmed, marker) {
				return &SourceTextIssue{Reason: "prompt_marker", Detail: marker}
			}
		}
	}
	return repeatedTokenIssue(lower)
}

// repeatedTokenIssue flags degenerate ASR loops ("dhe dhe dhe dhe dhe"), which
// are structurally valid text but carry no content. It only fires on texts
// with enough tokens for the share to be meaningful.
func repeatedTokenIssue(lower string) *SourceTextIssue {
	tokens := make([]string, 0, 16)
	for _, field := range strings.FieldsFunc(lower, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		if len([]rune(field)) >= 2 {
			tokens = append(tokens, field)
		}
	}
	if len(tokens) < 6 {
		return nil
	}
	counts := make(map[string]int, len(tokens))
	topToken, topCount := "", 0
	for _, token := range tokens {
		counts[token]++
		if counts[token] > topCount {
			topToken, topCount = token, counts[token]
		}
	}
	if float64(topCount)/float64(len(tokens)) > 0.6 {
		return &SourceTextIssue{Reason: "repeated_token", Detail: topToken}
	}
	return nil
}

// ValidateSourceText fails closed when text must not be injected. kind names
// the field for the error (for example "segment source_text").
func ValidateSourceText(kind, text string) error {
	if issue := InspectSourceText(text); issue != nil {
		return fmt.Errorf("%w: %s: %s", ErrNonCanonicalSourceText, kind, issue)
	}
	return nil
}

// canonicalEvidenceTranscript decides whether a clip transcript may be sent to
// the model. It returns the accepted text, or an empty string plus the stable
// drop reason. A dropped transcript removes the field from the prompt: the
// clip description and the segment brief stay, so the scene still has
// grounding, but the model is never invited to cite an unreliable fragment.
func canonicalEvidenceTranscript(text string) (string, string) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return "", ""
	}
	if issue := InspectSourceText(trimmed); issue != nil {
		return "", issue.Reason
	}
	if len(strings.Fields(trimmed)) < MinEvidenceTranscriptWords {
		return "", "fragment"
	}
	return trimmed, ""
}

// canonicalEvidenceDescription applies the structural rules to a clip
// description. Descriptions come from curated metadata and are usually one
// line, so no minimum length applies.
func canonicalEvidenceDescription(text string) string {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return ""
	}
	if issue := InspectSourceText(trimmed); issue != nil {
		return ""
	}
	return trimmed
}
