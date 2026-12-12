package vidrush

import (
	"strings"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// imageIntentPurpose is the only classification that decides whether a
// surface may become a portrait query. It is deliberately separate from the
// NER type: NER answers "this string looks like a name", linking answers
// "this string is the person/work/place X".
type imageIntentPurpose string

const (
	imageIntentNone       imageIntentPurpose = ""
	imageIntentPortrait   imageIntentPurpose = "portrait"
	imageIntentContextual imageIntentPurpose = "contextual"
)

type imageIntent struct {
	Purpose     imageIntentPurpose
	Query       string
	CanonicalID string
	EntityType  string
	Reason      string
}

// resolveImageIntent is the one NER -> linking -> query decision. It never
// turns a mention into a portrait unless the canonical identity is a person.
// The NER PERSON claim alone is not an identity: "Domenica In" and
// "L'ambiente di Amici" are the false positives this rule exists for.
func resolveImageIntent(segment scriptpkg.VidRushSegmentResult, entity scriptpkg.ExtractedEntity) imageIntent {
	surface := strings.TrimSpace(entity.Value)
	if surface == "" {
		return imageIntent{Purpose: imageIntentNone, Reason: "empty surface"}
	}
	canonicalID := canonicalImageEntityIDForSurface(segment, surface)
	if canonicalID == "" {
		canonicalID = strings.TrimSpace(entity.CanonicalID)
	}
	canonicalName := canonicalImageEntityName(segment, surface)
	if canonicalName == "" {
		canonicalName = surface
	}
	kind := canonicalImageEntityKindFromID(canonicalID)
	if kind == "WD" {
		// A Wikidata id proves that an identity was linked; the NER/manifest
		// still has to classify the surface as a person.
		if strings.EqualFold(normalizeAnnotationType(entity.Type), "PERSON") {
			kind = "PERSON"
		} else {
			kind = ""
		}
	}
	if kind == "" {
		// Without a canonical type only non-person types may keep their NER
		// classification. A PERSON claim without linking is exactly the
		// ambiguous surface that must not become a portrait.
		if fallback := normalizeAnnotationType(entity.Type); fallback != "PERSON" && fallback != "CONCEPT" {
			kind = fallback
		}
	}
	switch kind {
	case "PERSON":
		if len(strings.Fields(canonicalName)) < 2 {
			// A mononym is safe only when linking supplied a person/Wikidata
			// identity and a fuller canonical name.
			if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(canonicalID)), "person:") &&
				!strings.HasPrefix(strings.ToLower(strings.TrimSpace(canonicalID)), "wd:") {
				return imageIntent{Purpose: imageIntentNone, CanonicalID: canonicalID, EntityType: kind, Reason: "ambiguous mononym"}
			}
		}
		return imageIntent{
			Purpose:     imageIntentPortrait,
			Query:       canonicalName + " portrait",
			CanonicalID: canonicalID,
			EntityType:  kind,
		}
	case "ORG", "PLACE", "GPE", "LOC", "LOCATION", "CITY", "LANDMARK", "WORK_OF_ART", "WORK", "EVENT", "BRAND", "LOGO":
		query := firstImageIntentQuery(entity.SearchIntents)
		if query == "" {
			query = contextualEntityLabel(canonicalName, kind)
		}
		return imageIntent{
			Purpose:     imageIntentContextual,
			Query:       query,
			CanonicalID: canonicalID,
			EntityType:  kind,
		}
	default:
		if strings.EqualFold(normalizeAnnotationType(entity.Type), "PERSON") {
			// An unlinked person surface is fail-closed for portraits. A
			// caller-supplied contextual intent may still describe the scene,
			// but it is never a portrait.
			if query := firstImageIntentQuery(entity.SearchIntents); query != "" {
				return imageIntent{Purpose: imageIntentContextual, Query: query, CanonicalID: canonicalID, Reason: "unlinked person surface"}
			}
			return imageIntent{Purpose: imageIntentNone, CanonicalID: canonicalID, Reason: "unlinked person surface"}
		}
		query := firstImageIntentQuery(entity.SearchIntents)
		if query == "" {
			return imageIntent{Purpose: imageIntentNone, CanonicalID: canonicalID, Reason: "no canonical type and no search intent"}
		}
		return imageIntent{Purpose: imageIntentContextual, Query: query, CanonicalID: canonicalID, Reason: "untyped contextual intent"}
	}
}

// canonicalImageEntityIDForSurface resolves a surface through the canonical
// id map. The map keys are producer-provided and may differ in case or
// accents, so the join uses the same normalization as every other entity
// surface join in this package.
func canonicalImageEntityIDForSurface(segment scriptpkg.VidRushSegmentResult, surface string) string {
	for alias, canonicalID := range segment.Insights.ImageEntityCanonicalIDs {
		if normalizeEntityMatch(alias) == normalizeEntityMatch(surface) {
			return strings.TrimSpace(canonicalID)
		}
	}
	return ""
}

// canonicalImageEntityKindFromID maps a canonical id prefix to the annotation
// kind used by the image-intent policy. A "wd:" id is a linked identity, not
// a type; the caller resolves it with the NER/manifest classification.
func canonicalImageEntityKindFromID(canonicalID string) string {
	canonicalID = strings.ToLower(strings.TrimSpace(canonicalID))
	if canonicalID == "" {
		return ""
	}
	prefix := canonicalID
	if index := strings.IndexByte(canonicalID, ':'); index >= 0 {
		prefix = canonicalID[:index]
	}
	switch prefix {
	case "person":
		return "PERSON"
	case "wd":
		return "WD"
	case "work", "work_of_art":
		return "WORK_OF_ART"
	case "org", "organization", "company":
		return "ORG"
	case "place", "gpe", "loc", "location", "city", "landmark":
		return "GPE"
	case "event":
		return "EVENT"
	case "brand", "logo":
		return "BRAND"
	default:
		return ""
	}
}

// canonicalImageEntityKindForSurface is the binder-side guard: when linking
// has assigned a non-person identity, a PERSON-labelled NER surface must not
// bind a portrait. An unlinked surface returns "" and keeps the legacy
// fail-open path until the explicit opt-in is introduced.
func canonicalImageEntityKindForSurface(segment scriptpkg.VidRushSegmentResult, surface, fallbackID, entityType string) string {
	canonicalID := canonicalImageEntityIDForSurface(segment, surface)
	if canonicalID == "" {
		canonicalID = strings.TrimSpace(fallbackID)
	}
	kind := canonicalImageEntityKindFromID(canonicalID)
	if kind == "WD" {
		if strings.EqualFold(normalizeAnnotationType(entityType), "PERSON") {
			return "PERSON"
		}
		return ""
	}
	return kind
}

func firstImageIntentQuery(intents []string) string {
	for _, intent := range intents {
		if value := strings.TrimSpace(intent); value != "" {
			return value
		}
	}
	return ""
}

func contextualEntityLabel(name, kind string) string {
	label := map[string]string{
		"WORK":        "programma televisivo",
		"WORK_OF_ART": "opera",
		"ORG":         "organizzazione",
		"PLACE":       "luogo",
		"GPE":         "luogo",
		"LOC":         "luogo",
		"LOCATION":    "luogo",
		"CITY":        "città",
		"LANDMARK":    "monumento",
		"EVENT":       "evento",
		"BRAND":       "marchio",
		"LOGO":        "marchio",
	}[strings.ToUpper(strings.TrimSpace(kind))]
	if label == "" {
		return name
	}
	return name + " " + label
}
