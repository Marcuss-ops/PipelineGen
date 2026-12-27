package payloadcheck

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// EditorialDecision is one requested or delivered visual choice. Category is
// the overlay lane (or "clip" for the base visual); Required distinguishes a
// category the payload demanded from an optional enrichment that may legitimately
// find no candidate.
type EditorialDecision struct {
	Language string
	SceneID  string
	Category string
	ClipID   string
	StartMS  int64
	EndMS    int64
	Required bool
	Revision string
}

type EditorialDifference struct {
	Code     string `json:"code"`
	Language string `json:"language,omitempty"`
	SceneID  string `json:"scene_id,omitempty"`
	Category string `json:"category,omitempty"`
	Detail   string `json:"detail"`
	Blocking bool   `json:"blocking"`
}

type EditorialComparison struct {
	RequestedRevision string                `json:"requested_revision"`
	DeliveredRevision string                `json:"delivered_revision"`
	ExplicitRevision  bool                  `json:"explicit_revision"`
	Differences       []EditorialDifference `json:"differences,omitempty"`
}

func (c EditorialComparison) OK() bool {
	for _, d := range c.Differences {
		if d.Blocking {
			return false
		}
	}
	return true
}

func decisionKey(d EditorialDecision) string {
	return strings.Join([]string{
		strings.ToLower(strings.TrimSpace(d.Language)),
		strings.TrimSpace(d.SceneID),
		strings.ToLower(strings.TrimSpace(d.Category)),
	}, "\x00")
}

// CompareEditorialDecisions is the pure equivalence gate used before delivery.
// An explicit revision may explain a changed clip or window, but it NEVER
// explains a required overlay that simply disappeared.
func CompareEditorialDecisions(requested, delivered []EditorialDecision, explicitRevision bool) EditorialComparison {
	comparison := EditorialComparison{ExplicitRevision: explicitRevision}
	wanted := make(map[string]EditorialDecision, len(requested))
	for _, d := range requested {
		if len(requested) > 0 {
			if comparison.RequestedRevision == "" {
				comparison.RequestedRevision = d.Revision
			}
		}
		wanted[decisionKey(d)] = d
	}
	got := make(map[string]EditorialDecision, len(delivered))
	for _, d := range delivered {
		if comparison.DeliveredRevision == "" {
			comparison.DeliveredRevision = d.Revision
		}
		got[decisionKey(d)] = d
	}
	keys := make([]string, 0, len(wanted))
	for key := range wanted {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		req := wanted[key]
		act, ok := got[key]
		if !ok {
			code := "OPTIONAL_OVERLAY_ABSENT"
			if req.Required {
				code = "REQUIRED_OVERLAY_LOST"
			}
			comparison.Differences = append(comparison.Differences, EditorialDifference{
				Code: code, Language: req.Language, SceneID: req.SceneID, Category: req.Category,
				Detail:   fmt.Sprintf("requested %s was not present in the delivered plan", req.Category),
				Blocking: req.Required,
			})
			continue
		}
		if req.ClipID != "" && act.ClipID != "" && !strings.EqualFold(req.ClipID, act.ClipID) {
			comparison.Differences = append(comparison.Differences, EditorialDifference{
				Code: "CLIP_REPLACED", Language: req.Language, SceneID: req.SceneID, Category: req.Category,
				Detail:   fmt.Sprintf("clip %s delivered as %s", req.ClipID, act.ClipID),
				Blocking: !explicitRevision,
			})
		}
		if req.StartMS != 0 || req.EndMS != 0 {
			if req.StartMS != act.StartMS || req.EndMS != act.EndMS {
				comparison.Differences = append(comparison.Differences, EditorialDifference{
					Code: "PROTECTED_WINDOW_CHANGED", Language: req.Language, SceneID: req.SceneID, Category: req.Category,
					Detail:   fmt.Sprintf("window [%d,%d) delivered as [%d,%d)", req.StartMS, req.EndMS, act.StartMS, act.EndMS),
					Blocking: !explicitRevision,
				})
			}
		}
	}
	return comparison
}

func (c EditorialComparison) Summary() string {
	if len(c.Differences) == 0 {
		return "editorial_equivalence=exact"
	}
	parts := make([]string, 0, len(c.Differences))
	for _, d := range c.Differences {
		parts = append(parts, d.Code+"("+d.SceneID+"/"+d.Category+"): "+d.Detail+" blocking="+strconv.FormatBool(d.Blocking))
	}
	return "editorial_equivalence=" + strings.Join(parts, "; ")
}

// RequestedEditorialDecisions projects the payload's clip bindings and enabled
// overlay lanes into the comparison surface. It is deliberately transport-free
// and never mutates the envelope.
func RequestedEditorialDecisions(env *scriptpkg.GenerationEnvelopeV2) []EditorialDecision {
	if env == nil {
		return nil
	}
	var out []EditorialDecision
	for i := range env.Items {
		item := &env.Items[i]
		revision := strings.TrimSpace(item.EpisodeRevision)
		if revision == "" {
			revision = strings.TrimSpace(item.ID)
		}
		languages := item.Output.Languages
		if len(languages) == 0 {
			languages = []string{""}
		}
		for langIndex, language := range languages {
			lang := strings.TrimSpace(language)
			for pos, segment := range item.ScriptParams.Segments {
				scene := strings.TrimSpace(segment.ID)
				if scene == "" {
					scene = "segments[" + strconv.Itoa(pos) + "]"
				}
				categories := []string{"clip"}
				for category, toggle := range segment.OverlayCategories {
					if toggle == scriptpkg.ToggleEnabled {
						categories = append(categories, strings.TrimSpace(string(category)))
					}
				}
				if segment.ShortPhraseOverlay {
					categories = append(categories, string(scriptpkg.OverlayCategoryPhrases))
				}
				sort.Strings(categories)
				for _, category := range categories {
					decision := EditorialDecision{
						Language: lang, SceneID: scene, Category: category,
						StartMS: 0, EndMS: segment.DurationMS,
						Required: category != "clip" && langIndex == 0,
						Revision: revision,
					}
					if len(segment.ClipIDs) > 0 {
						decision.ClipID = strings.TrimSpace(segment.ClipIDs[0])
					}
					out = append(out, decision)
				}
			}
		}
	}
	return out
}

// DeliveredEditorialDecisions projects the certified result's scenes. A scene
// is emitted once per language carried by a certified localized render (or the
// source language when no render is present).
func DeliveredEditorialDecisions(result *contract.GenerateResult) []EditorialDecision {
	if result == nil {
		return nil
	}
	langs := map[string]struct{}{"": {}}
	for _, rendered := range result.LocalizedRenders {
		if strings.TrimSpace(rendered.SceneID) != "" {
			langs[strings.TrimSpace(string(rendered.Language))] = struct{}{}
		}
	}
	ordered := make([]string, 0, len(langs))
	for lang := range langs {
		ordered = append(ordered, lang)
	}
	sort.Strings(ordered)
	var out []EditorialDecision
	for _, scene := range result.Scenes {
		clipID := ""
		if scene.Clip != nil {
			clipID = strings.TrimSpace(scene.Clip.ID)
		}
		for _, lang := range ordered {
			out = append(out, EditorialDecision{
				Language: lang, SceneID: strings.TrimSpace(scene.ID), Category: "clip", ClipID: clipID,
				StartMS: 0, EndMS: scene.DurationMS,
			})
		}
	}
	return out
}

// EditorialEquivalenceWarnings compares the submitted payload with the
// delivered result without mutating either. It is advisory at submit time and
// becomes a blocking gate in CompareEditorialDecisions when a required
// category disappears without an explicit revision.
func EditorialEquivalenceWarnings(env *scriptpkg.GenerationEnvelopeV2, result *contract.GenerateResult) []string {
	if env == nil || result == nil {
		return nil
	}
	explicitRevision := false
	for i := range env.Items {
		if strings.TrimSpace(env.Items[i].EpisodeRevision) != "" {
			explicitRevision = true
			break
		}
	}
	comparison := CompareEditorialDecisions(RequestedEditorialDecisions(env), DeliveredEditorialDecisions(result), explicitRevision)
	if len(comparison.Differences) == 0 {
		return nil
	}
	return []string{comparison.Summary()}
}
