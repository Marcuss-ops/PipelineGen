package rustexec

import (
	"context"
	"fmt"
	"strings"

	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
	semantic "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/semantic"
)

func projectBundleToVisualEntities(result *semantic.ScriptSemanticResult, bundle *semantic.SemanticCandidateBundle) ([]semantic.VisualEntity, error) {
	if result == nil || bundle == nil {
		return nil, fmt.Errorf("semantic-engine: semantic bundle is required")
	}
	out := make([]semantic.VisualEntity, 0, len(bundle.Entities))
	identitiesByID := result.IdentityByID()
	for _, entity := range bundle.Entities {
		canonicalID := ""
		role := ""
		linkStatus := ""
		var searchIntents []string
		editorialDecision := false
		editorialSurface, editorialType := "", ""
		promptEcho, visualAdmission := false, false
		if entity.IdentityID != "" {
			identity, ok := identitiesByID[entity.IdentityID]
			if !ok {
				return nil, fmt.Errorf("semantic-engine: entity %q references missing linked identity %q", entity.Text, entity.IdentityID)
			}
			canonicalID = stableLocalCanonicalID(bundle.Fingerprint, entity, identity)
			role = strings.TrimSpace(identity.Role)
			linkStatus = strings.TrimSpace(identity.LinkStatus)
			if role != "named_entity" && role != "visual_concept" {
				return nil, fmt.Errorf("semantic-engine: identity %q has unsupported role %q", entity.IdentityID, role)
			}
			editorialDecision = identity.EditorialDecision
			editorialSurface, editorialType = identity.EditorialSurface, identity.EditorialType
			promptEcho, visualAdmission = identity.PromptEcho, identity.VisualAdmission
			canonicalID = linkedCanonicalEntityID(identity, canonicalID)
			searchIntents = make([]string, 0, len(identity.SearchIntents))
			for _, intent := range identity.SearchIntents {
				searchIntents = append(searchIntents, intent.Query)
			}
		}
		out = append(out, semantic.VisualEntity{
			Text: entity.Text, Type: scriptpkg.EntityType(entity.Kind), Score: float32(entity.Score),
			Start: entity.Start, End: entity.End, Evidence: entity.Evidence, IdentityID: entity.IdentityID, CanonicalID: canonicalID, LinkStatus: linkStatus,
			Role:              role,
			SearchIntents:     append([]string(nil), searchIntents...),
			EntityIndex:       bundle.Analyzers.EntityIndex,
			EditorialDecision: editorialDecision,
			EditorialSurface:  editorialSurface,
			EditorialType:     editorialType,
			PromptEcho:        promptEcho,
			VisualAdmission:   visualAdmission,
		})
	}
	return out, nil
}

func validateSemanticReferences(bundle *semantic.SemanticCandidateBundle, knownIdentities map[string]struct{}) error {
	known := func(id string) bool { _, ok := knownIdentities[id]; return ok }
	for _, entity := range bundle.Entities {
		if !known(entity.IdentityID) {
			return fmt.Errorf("entity %q references unknown identity %q", entity.Text, entity.IdentityID)
		}
	}
	for _, fact := range bundle.EntityFacts {
		if !known(fact.SubjectEntityID) {
			return fmt.Errorf("entity fact %q references unknown subject %q", fact.ID, fact.SubjectEntityID)
		}
		if fact.TargetEntityID != "" && !known(fact.TargetEntityID) {
			return fmt.Errorf("entity fact %q references unknown target %q", fact.ID, fact.TargetEntityID)
		}
	}
	for _, relation := range bundle.Relations.CoMentions {
		if !known(relation.LeftID) || !known(relation.RightID) {
			return fmt.Errorf("co-mention references an unknown identity")
		}
	}
	for _, relation := range bundle.Relations.AssertedRelations {
		if !known(relation.SourceID) || !known(relation.TargetID) {
			return fmt.Errorf("asserted relation references an unknown identity")
		}
	}
	for _, proposal := range bundle.Proposals {
		for _, id := range proposal.EntityIDs {
			if !known(id) {
				return fmt.Errorf("visual proposal references unknown identity %q", id)
			}
		}
	}
	facts := make(map[string]struct{}, len(bundle.EntityFacts))
	for _, fact := range bundle.EntityFacts {
		facts[fact.ID] = struct{}{}
	}
	for _, fact := range bundle.EntityFacts {
		for _, id := range fact.VisualConceptIDs {
			if !known(id) {
				return fmt.Errorf("entity fact %q references unknown visual concept %q", fact.ID, id)
			}
		}
	}
	for _, summary := range bundle.MicroSummaries {
		if summary.SubjectEntityID != "" && !known(summary.SubjectEntityID) {
			return fmt.Errorf("micro summary %q references unknown subject %q", summary.ID, summary.SubjectEntityID)
		}
		for _, id := range summary.EvidenceFactIDs {
			if _, ok := facts[id]; !ok {
				return fmt.Errorf("micro summary %q references unknown fact %q", summary.ID, id)
			}
		}
	}
	return nil
}

// SemanticCandidates keeps the per-scene contract for callers that have no
// batch. It is one engine call for one scene, never a second analysis path.
func (a *SemanticEngineAdapter) SemanticCandidates(ctx context.Context, language, sourceText string, _ int) (*semantic.SemanticCandidateBundle, error) {
	bundles, err := a.SemanticBundles(ctx, language, []semantic.SemanticSceneInput{{SceneID: "scene", Text: sourceText}})
	if err != nil {
		return nil, err
	}
	bundle, ok := bundles["scene"]
	if !ok {
		return nil, fmt.Errorf("semantic-engine: manifest omitted the requested scene")
	}
	return bundle, nil
}

var _ semantic.SceneSemanticAnalyzer = (*SemanticEngineAdapter)(nil)
var _ semantic.SceneSemanticBatchAnalyzer = (*SemanticEngineAdapter)(nil)
