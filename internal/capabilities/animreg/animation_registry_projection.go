package animreg

import "strings"

// AnimationCandidates is the package-level read-only projection used by
// planners and render adapters. All animation groups query this same registry.
func AnimationCandidates(group string) []string {
	return canonicalAnimationRegistry.Candidates(group)
}

func AnimationSelectable(id, group string) bool {
	return canonicalAnimationRegistry.Selectable(id, group)
}

func AnimationRendererSupported(id string) bool {
	return canonicalAnimationRegistry.RendererSupported(id)
}

func AnimationRandomCandidates(group string) []string {
	return canonicalAnimationRegistry.RandomCandidates(group)
}

func AnimationIsRetired(id string) bool { return canonicalAnimationRegistry.IsRetired(id) }

// AnimationAutomaticallySelectable is the package-level projection used by the
// producer pools.
func AnimationAutomaticallySelectable(id string) bool {
	return canonicalAnimationRegistry.AutomaticallySelectable(id)
}

func RetiredAnimationCandidates(group string) []string {
	return canonicalAnimationRegistry.RetiredCandidates(group)
}

// AnimationEntryFamilies returns the registry families of one animation id.
// The second result is false when the id is unknown to the registry.
func AnimationEntryFamilies(id string) ([]string, bool) {
	return canonicalAnimationRegistry.FamiliesOf(id)
}

func AnimationWordCount(id string) (int, bool) { return canonicalAnimationRegistry.WordCount(id) }

func AnimationLaneCompatible(id, lane string) bool {
	return canonicalAnimationRegistry.LaneCompatible(id, lane)
}

func AnimationTargetCandidates(target string) []string {
	return canonicalAnimationRegistry.TargetCandidates(target)
}

func AnimationSupportsTarget(id, target string) bool {
	return canonicalAnimationRegistry.SupportsTarget(id, target)
}

func AnimationMapTypeBasemap(mapType string) (string, bool) {
	return canonicalAnimationRegistry.MapTypeBasemap(mapType)
}

func AnimationRegistryMapTypeDefault() string {
	if canonicalAnimationRegistry == nil {
		return ""
	}
	return canonicalAnimationRegistry.mapTypeDefault
}

func AnimationSupportsMapType(mapType string) bool {
	return canonicalAnimationRegistry.SupportsMapType(mapType)
}

func AnimationMapCompositionCandidates(pinCount int) []string {
	return canonicalAnimationRegistry.MapCompositionEligible(pinCount)
}

// ItemMotionGroups is the package-level projection of the registry-owned
// overlay-kind → motion-group mapping.
func ItemMotionGroups(kind string) []string {
	return canonicalAnimationRegistry.ItemMotionGroups(kind)
}

func ItemDefaultMotionGroups() []string {
	return canonicalAnimationRegistry.ItemDefaultMotionGroups()
}

func ItemNumberMotionGroups(template string) []string {
	return canonicalAnimationRegistry.ItemNumberMotionGroups(template)
}

func ItemChartGroups() []string {
	return canonicalAnimationRegistry.ItemChartGroups()
}

func ItemChartParams() []string {
	return canonicalAnimationRegistry.ItemChartParams()
}

// VisualIntents is the package-level projection of the registry-owned
// semantic-type → visual-intent table.
func VisualIntents() map[string]VisualIntentSpec {
	return canonicalAnimationRegistry.VisualIntents()
}

// Canonical returns the process-wide registry loaded from the embedded JSON.
func Canonical() *AnimationRegistry { return canonicalAnimationRegistry }

// MotionFamilies returns the planner family tag ("classic", "didone",
// "typewriter") for every active numeric motion, derived from the registry's
// chronontemplate_family. The Rust planner uses this map instead of inferring a
// family from an id prefix, so a renamed or newly registered motion is
// classified correctly without touching the planner (ANIMRAND-12).
func MotionFamilies() map[string]string {
	out := make(map[string]string, len(canonicalAnimationRegistry.entries))
	for _, entry := range canonicalAnimationRegistry.entries {
		if entry.Status != "active" || !entry.RendererSupported {
			continue
		}
		if family, ok := numericFamilyTag(entry.ChrononTemplateFamily); ok {
			out[entry.ID] = family
		}
	}
	return out
}

func numericFamilyTag(templateFamily string) (string, bool) {
	switch templateFamily {
	case "date_v1", "metric_v1":
		return "classic", true
	case "date_didone_v1", "metric_didone_v1":
		return "didone", true
	case "date_typewriter_v1", "metric_typewriter_v1":
		return "typewriter", true
	default:
		return "", false
	}
}

// PhraseMotionFamilies returns the planner's visual family for every active
// phrase motion. The value comes from explicit registry metadata
// (`phrase_family`, otherwise a specific family tag or the ChrononTemplate
// family), never from the id prefix. A new phrase entry without a family is a
// registry bug: TestPhraseMotionFamiliesCoversEveryActivePhrase fails until it
// declares one.
func PhraseMotionFamilies() map[string]string {
	out := make(map[string]string)
	for _, entry := range canonicalAnimationRegistry.entries {
		if entry.Status != "active" || !entry.RendererSupported || !isPhraseMotionEntry(entry) {
			continue
		}
		if family, ok := phraseFamilyTag(entry); ok {
			out[entry.ID] = family
		}
	}
	return out
}

// PhraseMotionDurationBounds returns the declared frame interval of every
// active phrase motion, keyed by id. ChrononTemplate owns the definition and
// the registry projects it; the planner refuses a candidate whose declared
// minimum exceeds the item's own frame budget. A motion without a declared
// interval is adaptive (typewriter gestures) and stays eligible.
func PhraseMotionDurationBounds() map[string]MotionDurationBounds {
	out := make(map[string]MotionDurationBounds)
	for _, entry := range canonicalAnimationRegistry.entries {
		if entry.Status != "active" || !entry.RendererSupported || entry.DurationBounds == nil {
			continue
		}
		if !isPhraseMotionEntry(entry) {
			continue
		}
		out[entry.ID] = *entry.DurationBounds
	}
	return out
}

func isPhraseMotionEntry(entry AnimationEntry) bool {
	for _, family := range entry.Families {
		if strings.HasPrefix(family, "phrase.") {
			return true
		}
	}
	for _, target := range entry.Targets {
		switch target {
		case "short_phrase", "phrase", "important_phrase", "long_phrase":
			return true
		}
	}
	return false
}

func phraseFamilyTag(entry AnimationEntry) (string, bool) {
	if entry.PhraseFamily != "" {
		return entry.PhraseFamily, true
	}
	// Specific families win over the wider modern_apple tag, regardless of
	// their order in the registry array (Apple Clean entries carry both).
	for _, family := range entry.Families {
		switch family {
		case "phrase.classic_apple":
			return "classic_apple", true
		case "phrase.apple_clean":
			return "apple_clean", true
		case "phrase.documentary":
			return "documentary", true
		case "phrase.3d":
			return "text_3d", true
		}
	}
	for _, family := range entry.Families {
		if family == "phrase.modern_apple" {
			return "modern_apple", true
		}
	}
	if entry.ChrononTemplateFamily == "web_phrase_v1" {
		return "web", true
	}
	return "", false
}

// AnimationCandidatesForFamily returns the selectable ids of one group that
// carry the requested ChrononTemplate presentation family. The empty result is
// the precise drift signal TR-12 needs: a family requested by a payload has no
// renderable motion in the certified registry.
func AnimationCandidatesForFamily(group, family string) []string {
	family = strings.TrimSpace(family)
	if family == "" {
		return nil
	}
	out := make([]string, 0)
	for _, id := range AnimationCandidates(group) {
		for _, entry := range canonicalAnimationRegistry.Entries() {
			if entry.ID == id && strings.EqualFold(entry.ChrononTemplateFamily, family) {
				out = append(out, id)
				break
			}
		}
	}
	return out
}
