package script

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// Clip semantic gate (ticket 10, step 5). A clip of war footage once ended up
// in a wedding episode because nothing compared the clip's meaning with the
// episode's theme. The gate is advisory by default: a similarity below the
// threshold is a WARNING the operator sees before submit, while an explicit
// negative topic is an ERROR. Unmeasured clips are named as unmeasured — a
// gate that cannot see the clip must never read as a pass.

const (
	// ClipSemanticMinSimilarityEnv tunes the advisory threshold.
	ClipSemanticMinSimilarityEnv = "VELOX_CLIP_SEMANTIC_MIN_SIMILARITY"
	// DefaultClipSemanticMinSimilarity is the documented floor.
	DefaultClipSemanticMinSimilarity = 0.30
)

// ClipSemanticFit is one clip's verdict against an episode theme.
type ClipSemanticFit struct {
	// Measured is false when the clip has no text embedding or the theme
	// could not be embedded. Callers report that explicitly.
	Measured bool
	// Similarity is the cosine similarity in [-1, 1].
	Similarity float64
	// NegativeTopics are the clip's explicit constraints that the theme
	// violates. Non-empty is an error, never a warning.
	NegativeTopics []string
	// Reason explains an unmeasured verdict (missing text, missing vector,
	// dimension mismatch). It is reported verbatim so the operator can fix
	// the index instead of guessing.
	Reason string
}

// ClipSemanticReader compares a bound clip with an episode theme. It is a port
// so the preflight never depends on the media plane directly.
type ClipSemanticReader interface {
	Fit(ctx context.Context, clipID, theme string) (ClipSemanticFit, error)
}

// clipSemanticMinSimilarity reads the env knob. A malformed or out-of-range
// value falls back to the documented default instead of disabling the gate.
func clipSemanticMinSimilarity() float64 {
	raw := strings.TrimSpace(os.Getenv(ClipSemanticMinSimilarityEnv))
	if raw == "" {
		return DefaultClipSemanticMinSimilarity
	}
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil || value < 0 || value > 1 {
		return DefaultClipSemanticMinSimilarity
	}
	return value
}

// collectPreflightClipSemantics runs the gate over every fixed-section clip
// (intro, coda, post-segment) of a final-job payload.
func (h *HandlerGenerate) collectPreflightClipSemantics(ctx context.Context, env *scriptpkg.GenerationEnvelopeV2, report *preflightReport) {
	if env == nil || report == nil || !env.FinalJob {
		return
	}
	threshold := clipSemanticMinSimilarity()
	for index, item := range env.Items {
		label := strings.TrimSpace(item.ID)
		if label == "" {
			label = fmt.Sprintf("items[%d]", index)
		}
		theme := strings.TrimSpace(item.Title)
		clips := editorialClipIDs(item)
		if len(clips) == 0 {
			continue
		}
		if theme == "" {
			report.Warnings = append(report.Warnings, fmt.Sprintf(
				"%s: CLIP_SEMANTIC_THEME_MISSING: intro/coda clip presenti ma item.title è vuoto; similarità non calcolabile", label))
			continue
		}
		if h.preflightClipSemantic == nil {
			report.Warnings = append(report.Warnings, fmt.Sprintf(
				"%s: CLIP_SEMANTIC_UNMEASURED: lettore embedding non cablato; %d clip intro/coda non confrontate con il tema (soglia %.2f)",
				label, len(clips), threshold))
			continue
		}
		for _, clipID := range clips {
			fit, err := h.preflightClipSemantic.Fit(ctx, clipID, theme)
			if err != nil {
				report.Warnings = append(report.Warnings, fmt.Sprintf(
					"%s: CLIP_SEMANTIC_UNMEASURED: %s: %v", label, clipID, err))
				continue
			}
			if !fit.Measured {
				reason := strings.TrimSpace(fit.Reason)
				if reason == "" {
					reason = "nessun embedding/testo indicizzato"
				}
				report.Warnings = append(report.Warnings, fmt.Sprintf(
					"%s: CLIP_SEMANTIC_UNMEASURED: %s: %s; tema %q non confrontato",
					label, clipID, reason, theme))
				continue
			}
			if len(fit.NegativeTopics) > 0 {
				report.Errors = append(report.Errors, fmt.Sprintf(
					"%s: CLIP_SEMANTIC_NEGATIVE_TOPIC: %s viola i vincoli negativi %s per il tema %q",
					label, clipID, strings.Join(fit.NegativeTopics, ", "), theme))
				continue
			}
			if fit.Similarity < threshold {
				report.Warnings = append(report.Warnings, fmt.Sprintf(
					"%s: CLIP_SEMANTIC_OFF_THEME: %s similarità %.2f < soglia %.2f per il tema %q",
					label, clipID, fit.Similarity, threshold, theme))
			}
		}
	}
}

// editorialClipIDs returns the ordered, deduplicated clip ids the fixed
// sections bind. The same clip in intro and coda is compared once.
func editorialClipIDs(item scriptpkg.GenerationItemV2) []string {
	seen := make(map[string]struct{})
	out := make([]string, 0, 8)
	add := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	if item.Intro != nil {
		for _, id := range item.Intro.NormalizedClipIDs() {
			add(id)
		}
	}
	if item.Outro != nil {
		for _, id := range item.Outro.NormalizedClipIDs() {
			add(id)
		}
	}
	if intro := item.MediaPlan.Intro; intro != nil {
		for _, clip := range intro.Clips {
			add(clip.AssetID)
		}
	}
	for _, post := range item.MediaPlan.PostSegments {
		for _, clip := range post.Clips {
			add(clip.AssetID)
		}
	}
	return out
}
