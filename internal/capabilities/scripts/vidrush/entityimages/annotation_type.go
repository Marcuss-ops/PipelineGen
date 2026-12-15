package entityimages

import "strings"

// NormalizeAnnotationType folds annotation spellings onto the canonical
// uppercase entity kind.
func NormalizeAnnotationType(raw string) string {
	return strings.ToUpper(strings.TrimSpace(raw))
}

// MaxSemanticVerificationCandidates bounds how many provider candidates one
// semantic query sends to the pixel/VLM verifier.
const MaxSemanticVerificationCandidates = 8
