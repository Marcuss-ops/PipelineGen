package vidrush

import (
	"context"
	"sort"
	"strings"
	"unicode"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/images/entitycatalog"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/asset"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// BindSemanticPersonImages reconciles whole-script semantic identities with
// VidRush's already verified entity-image catalog. The script-level semantic
// plan is produced after incremental VidRush has finished, so a person omitted
// by local NER otherwise never reaches the entity-image lane. This method is
// catalog-only: it performs no image search and admits only an exact person
// identity mentioned in a scene with a usable, content-addressed catalog asset.
func (p *VidRushMaterializationProcessor) BindSemanticPersonImages(ctx context.Context, result *contract.GenerateResult) (int, error) {
	if p == nil || p.catalog == nil || result == nil || result.SemanticProductionPlan == nil || len(result.Scenes) == 0 {
		return 0, nil
	}
	identities := make(map[string]entitycatalog.PersonIdentity, len(result.SemanticProductionPlan.Identity))
	for _, planned := range result.SemanticProductionPlan.Identity {
		if !planned.Media || !strings.EqualFold(strings.TrimSpace(planned.Kind), "PERSON") || len(strings.Fields(planned.Surface)) < 2 {
			continue
		}
		identity, err := entitycatalog.CanonicalizePersonName(planned.Surface)
		if err != nil || identity.CanonicalEntityID == "" {
			continue
		}
		identities[strings.TrimSpace(planned.ID)] = identity
	}
	if len(identities) == 0 {
		return 0, nil
	}

	// Index only entity-card/search units for the identity. SceneIDs carries
	// later occurrences that reuse one catalog lookup; exact source text is
	// checked again below before each scene is annotated.
	type plannedOccurrence struct {
		identity entitycatalog.PersonIdentity
		surface  string
		sceneID  string
	}
	occurrences := make(map[string]plannedOccurrence)
	for _, unit := range result.SemanticProductionPlan.Units {
		if unit.Recipe != "entity_search" && unit.Recipe != "entity_card" {
			continue
		}
		if len(unit.EntityIDs) != 1 {
			continue
		}
		identity, ok := identities[strings.TrimSpace(unit.EntityIDs[0])]
		if !ok {
			continue
		}
		planned := result.SemanticProductionPlan.Identity
		var surface string
		for _, candidate := range planned {
			if strings.TrimSpace(candidate.ID) == strings.TrimSpace(unit.EntityIDs[0]) {
				surface = strings.TrimSpace(candidate.Surface)
				break
			}
		}
		if surface == "" {
			continue
		}
		sceneIDs := append([]string(nil), unit.SceneIDs...)
		if strings.TrimSpace(unit.SceneID) != "" {
			sceneIDs = append(sceneIDs, unit.SceneID)
		}
		for _, sceneID := range sceneIDs {
			sceneID = strings.TrimSpace(sceneID)
			if sceneID == "" {
				continue
			}
			key := identity.CanonicalEntityID + "\x1f" + sceneID
			occurrences[key] = plannedOccurrence{identity: identity, surface: surface, sceneID: sceneID}
		}
	}
	if len(occurrences) == 0 {
		return 0, nil
	}
	occurrenceKeys := make([]string, 0, len(occurrences))
	for key := range occurrences {
		occurrenceKeys = append(occurrenceKeys, key)
	}
	sort.Strings(occurrenceKeys)

	pools := make(map[string][]scriptpkg.SegmentAssetCandidate, len(identities))
	for _, key := range occurrenceKeys {
		occurrence := occurrences[key]
		if _, loaded := pools[occurrence.identity.CanonicalEntityID]; loaded {
			continue
		}
		pool, err := entityImageCatalogCandidates(ctx, p.catalog, occurrence.identity, entityImageCatalogPoolSize, p.contentStore, 1)
		if err != nil {
			return 0, err
		}
		usable := make([]scriptpkg.SegmentAssetCandidate, 0, len(pool.Candidates))
		for _, candidate := range pool.Candidates {
			if asset.ResolveContentAddress(candidate.ContentSHA256) == "" || !imageCandidateIsReady(candidate) {
				continue
			}
			usable = append(usable, candidate)
		}
		pools[occurrence.identity.CanonicalEntityID] = usable
	}

	bound := 0
	usedByIdentity := make(map[string]map[string]struct{}, len(pools))
	for _, key := range occurrenceKeys {
		occurrence := occurrences[key]
		pool := pools[occurrence.identity.CanonicalEntityID]
		if len(pool) == 0 {
			continue
		}
		for sceneIndex := range result.Scenes {
			scene := &result.Scenes[sceneIndex]
			if strings.TrimSpace(scene.ID) != occurrence.sceneID {
				continue
			}
			text := sceneTextForLanguage(*scene, result.SourceLanguage)
			span, ok := exactPersonSpan(text, occurrence.surface)
			if !ok || hasOrganizationAppositive(text, occurrence.surface) {
				continue
			}
			if existing := entityForSurface(scene.Annotations, occurrence.surface); existing != nil {
				if !strings.EqualFold(scriptpkg.NormalizeAnnotationType(existing.Type), "PERSON") {
					continue
				}
				if existing.Image != nil && strings.TrimSpace(existing.Image.SHA256) != "" {
					continue
				}
			}
			used := usedByIdentity[occurrence.identity.CanonicalEntityID]
			if used == nil {
				used = make(map[string]struct{})
				usedByIdentity[occurrence.identity.CanonicalEntityID] = used
			}
			candidate := pool[(len(used))%len(pool)]
			candidate = withStableImageAssetID(candidate)
			sha := asset.ResolveContentAddress(candidate.ContentSHA256)
			if sha == "" || strings.TrimSpace(candidate.AssetID) == "" {
				continue
			}
			used[sha] = struct{}{}
			if scene.Annotations == nil {
				scene.Annotations = &scriptpkg.SceneAnnotations{Version: 1, Language: string(result.SourceLanguage)}
			}
			entity := scriptpkg.AnnotatedEntity{
				ID:   "entity-catalog-" + strings.ReplaceAll(occurrence.identity.CanonicalEntityID, ":", "-"),
				Text: span.Text, CanonicalName: occurrence.surface, Type: "PERSON", Role: "named_entity",
				Confidence: 1, LinkStatus: "linked", CanonicalEntityID: occurrence.identity.CanonicalEntityID,
				Mentions: []scriptpkg.AnnotationSpan{span}, EditorialDecision: true,
				EditorialSurface: span.Text, EditorialType: "PERSON", VisualAdmission: true,
				Image: &scriptpkg.EntityImageBinding{
					Status: "bound", AssetID: candidate.AssetID, DriveLink: candidate.DriveLink,
					DriveFileID: entityImageDriveFileID(candidate), PreviewURL: entityImagePreviewURL(candidate),
					SHA256: sha, MediaType: candidate.MIMEType, LocalPath: candidate.LocalPath,
					Source: candidate.Provider,
				},
			}
			if existing := entityForSurface(scene.Annotations, occurrence.surface); existing != nil {
				*existing = entity
			} else {
				scene.Annotations.PrimaryEntities = append(scene.Annotations.PrimaryEntities, entity)
			}
			bound++
			break
		}
	}
	return bound, nil
}

func imageCandidateIsReady(candidate scriptpkg.SegmentAssetCandidate) bool {
	return strings.TrimSpace(candidate.LocalPath) != "" || strings.TrimSpace(candidate.DriveLink) != ""
}

func sceneTextForLanguage(scene contract.Scene, language contract.Language) string {
	if text := strings.TrimSpace(scene.Text[language]); text != "" {
		return text
	}
	for _, text := range scene.Text {
		if strings.TrimSpace(text) != "" {
			return text
		}
	}
	return ""
}

func exactPersonSpan(text, surface string) (scriptpkg.AnnotationSpan, bool) {
	haystack := []rune(strings.ToLower(text))
	needle := []rune(strings.ToLower(strings.TrimSpace(surface)))
	if len(needle) == 0 || len(needle) > len(haystack) {
		return scriptpkg.AnnotationSpan{}, false
	}
	for start := 0; start+len(needle) <= len(haystack); start++ {
		match := true
		for i := range needle {
			if haystack[start+i] != needle[i] {
				match = false
				break
			}
		}
		if !match || (start > 0 && unicode.IsLetter(haystack[start-1])) || (start+len(needle) < len(haystack) && unicode.IsLetter(haystack[start+len(needle)])) {
			continue
		}
		original := []rune(text)
		return scriptpkg.AnnotationSpan{Text: string(original[start : start+len(needle)]), StartRune: start, EndRune: start + len(needle), Kind: "PERSON"}, true
	}
	return scriptpkg.AnnotationSpan{}, false
}

func hasOrganizationAppositive(text, surface string) bool {
	span, ok := exactPersonSpan(text, surface)
	if !ok {
		return false
	}
	runes := []rune(strings.ToLower(text))
	before := string(runes[max(0, span.StartRune-36):span.StartRune])
	after := string(runes[span.EndRune:min(len(runes), span.EndRune+56)])
	for _, cue := range []string{"società", "azienda", "società di produzione", "casa di produzione", "network", "emittente", "studio televisivo"} {
		if strings.Contains(before, cue) && len([]rune(before[strings.LastIndex(before, cue)+len(cue):])) <= 18 {
			return true
		}
		if strings.Contains(after, cue) && len([]rune(after[:strings.Index(after, cue)])) <= 22 {
			return true
		}
	}
	return false
}

func entityForSurface(annotations *scriptpkg.SceneAnnotations, surface string) *scriptpkg.AnnotatedEntity {
	if annotations == nil {
		return nil
	}
	want := strings.ToLower(strings.TrimSpace(surface))
	for i := range annotations.PrimaryEntities {
		entity := &annotations.PrimaryEntities[i]
		if strings.ToLower(strings.TrimSpace(entity.CanonicalName)) == want || strings.ToLower(strings.TrimSpace(entity.Text)) == want {
			return entity
		}
	}
	for i := range annotations.SecondaryEntities {
		entity := &annotations.SecondaryEntities[i]
		if strings.ToLower(strings.TrimSpace(entity.CanonicalName)) == want || strings.ToLower(strings.TrimSpace(entity.Text)) == want {
			return entity
		}
	}
	return nil
}
