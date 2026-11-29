// Package semanticplan owns the semantic production plan: the executable view
// derived from one analysed batch (consolidation + identities) under the run's
// media budget. It is pure contract manipulation — no runner, no I/O — so it
// lives beside the contract it builds instead of inside the capability's root
// compatibility facade.
package semanticplan

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	generationcontract "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contracts/generation"

	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	semanticscript "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/semantic"
)

// Schema versions the planner-owned execution view.
const Schema = "semantic_production_plan.v1"

// Config bounds the compositions a run may produce.
// Zero values fall back to the certified defaults; the overlay planner still
// enforces its own independent image ceiling.
type Config struct {
	// MaxMediaUnits caps external asset searches per run.
	MaxMediaUnits int
	// MaxMediaUnitsPerScene caps the searched compositions anchored in one
	// scene, mirroring the certified two-images-per-scene budget.
	MaxMediaUnitsPerScene int
}

// DefaultConfig returns the certified run budget: twenty materialized images
// per run and two per scene, the same ceilings the overlay compiler enforces.
func DefaultConfig() Config {
	return Config{MaxMediaUnits: 20, MaxMediaUnitsPerScene: 2}
}

func (c Config) normalized() Config {
	defaults := DefaultConfig()
	if c.MaxMediaUnits <= 0 {
		c.MaxMediaUnits = defaults.MaxMediaUnits
	}
	if c.MaxMediaUnitsPerScene <= 0 {
		c.MaxMediaUnitsPerScene = defaults.MaxMediaUnitsPerScene
	}
	return c
}

// PlanScriptProduction turns one analysed batch into the planner-owned view:
// the consolidated projection, its executable plan and the search feedback the
// plan currently reports. A worker without the consolidation projection yields
// nils, so older deployments keep their existing planning unchanged.
//
// The script-level identity registry is read exactly once from the result. It
// is never re-merged from the scene bundles, which now carry only referenced
// ids.
func PlanScriptProduction(result *semanticscript.ScriptSemanticResult, configs ...Config) (*contract.SemanticVisualConsolidation, *contract.SemanticProductionPlan, *contract.SemanticSearchFeedback, error) {
	if result == nil {
		return nil, nil, nil, nil
	}
	consolidation := result.Consolidation
	if consolidation == nil {
		return nil, nil, nil, nil
	}
	config := DefaultConfig()
	if len(configs) > 0 {
		config = configs[0]
	}
	plan, err := BuildPlan(consolidation, result.Identities, config)
	if err != nil {
		// The consolidation itself stays visible for audit; only the executable
		// plan is withheld, because a broken plan must never drive a render.
		return consolidation, nil, nil, err
	}
	return consolidation, plan, plan.SearchFeedback(), nil
}

// BuildPlan applies the run budget to the consolidated view.
// It fails closed on a broken projection: an unknown represented candidate, a
// fact that is neither represented nor explained, a duplicated candidate id or
// an unreachable identity reference is an error, not a silent omission.
func BuildPlan(consolidation *contract.SemanticVisualConsolidation, identities []contract.SemanticIdentity, config Config) (*contract.SemanticProductionPlan, error) {
	if consolidation == nil {
		return nil, fmt.Errorf("semantic production plan: consolidation is required")
	}
	if consolidation.Schema != "visual_consolidation.v1" {
		return nil, fmt.Errorf("semantic production plan: unsupported consolidation schema %q", consolidation.Schema)
	}
	config = config.normalized()
	knownIdentities := make(map[string]contract.SemanticIdentity, len(identities))
	for _, identity := range identities {
		knownIdentities[identity.ID] = identity
	}
	// BrainRust already ranked and ordered the candidates editorially. Go owns
	// availability and budget only: it must never rewrite semantic importance,
	// so the engine order is preserved verbatim.
	candidates := append([]contract.SemanticProductionCandidate(nil), consolidation.ProductionCandidates...)

	plan := &contract.SemanticProductionPlan{
		Schema:           Schema,
		Units:            make([]generationcontract.SemanticProductionUnit, 0, len(candidates)),
		Coverage:         generationcontract.SemanticProductionCoverage{CanonicalFacts: len(consolidation.Facts)},
		FactsByCandidate: make(map[string][]string, len(candidates)),
		CoveredFacts:     make(map[string]bool, len(consolidation.Facts)),
		IdentityByID:     knownIdentities,
	}
	plan.Metrics.RawCandidates = len(candidates)
	plan.Metrics.CanonicalFacts = len(consolidation.Facts)
	admitted := make(map[string]struct{}, len(candidates))
	candidateFacts := make(map[string][]string, len(candidates))
	assetOwner := make(map[string]string)
	sceneMedia := make(map[string]int)
	mediaUnits := 0
	seenIDs := make(map[string]struct{}, len(candidates))
	for _, candidate := range candidates {
		if strings.TrimSpace(candidate.ID) == "" || strings.TrimSpace(candidate.Recipe) == "" {
			return nil, fmt.Errorf("semantic production plan: candidate without id or recipe")
		}
		if candidate.Rank <= 0 {
			return nil, fmt.Errorf("semantic production plan: candidate %q has invalid rank %d", candidate.ID, candidate.Rank)
		}
		if _, duplicate := seenIDs[candidate.ID]; duplicate {
			return nil, fmt.Errorf("semantic production plan: duplicate candidate id %q", candidate.ID)
		}
		seenIDs[candidate.ID] = struct{}{}
		for _, entityID := range candidate.EntityIDs {
			if _, ok := knownIdentities[entityID]; !ok {
				return nil, fmt.Errorf("semantic production plan: candidate %q references unknown identity %q", candidate.ID, entityID)
			}
		}
		unit := generationcontract.SemanticProductionUnit{
			CandidateID: candidate.ID, Recipe: candidate.Recipe, Rank: candidate.Rank,
			Priority:  candidate.Priority,
			SceneID:   candidate.SceneID,
			SceneIDs:  append([]string(nil), candidate.SceneIDs...),
			EntityIDs: append([]string(nil), candidate.EntityIDs...),
			FactIDs:   append([]string(nil), candidate.FactIDs...),
			Title:     candidate.Title, Evidence: candidate.Evidence, Start: candidate.Start, End: candidate.End,
			AssetKey:      candidate.AssetKey,
			RequiresMedia: candidate.RequiresMedia,
			Queries:       append([]generationcontract.SemanticSearchQuery(nil), candidate.Queries...),
			Status:        contract.ProductionUnitPlanned,
			SearchStatus:  contract.ProductionSearchPending,
		}
		if candidate.RequiresMedia && strings.TrimSpace(candidate.AssetKey) == "" {
			return nil, fmt.Errorf("semantic production plan: media candidate %q has no asset key", candidate.ID)
		}
		if candidate.RequiresMedia {
			if reason := weakVisualEntityQuery(candidate, knownIdentities); reason != "" {
				unit.Status = contract.ProductionUnitSkipped
				unit.SearchStatus = contract.ProductionSearchFailed
				unit.DroppedReason = reason
				unit.Queries = nil
				// No retrieval was attempted, so this is not a skipped search.
			} else if owner, reused := assetOwner[candidate.AssetKey]; reused {
				// One retrieval per asset key: the later composition reuses the
				// bytes and must not issue a second external search.
				unit.Status = contract.ProductionUnitReuse
				unit.ReusedFrom = owner
				unit.SearchStatus = contract.ProductionSearchReuse
				if len(unit.Queries) > 0 {
					plan.Metrics.DuplicateQueriesDrop += len(unit.Queries)
					unit.Queries = nil
				}
				plan.Metrics.ReusedAssets++
			} else if sceneMedia[candidate.SceneID] >= config.MaxMediaUnitsPerScene {
				unit.Status = contract.ProductionUnitDroppedSceneBudget
				unit.SearchStatus = contract.ProductionSearchFailed
				unit.DroppedReason = fmt.Sprintf("scene %q already holds %d searched compositions", candidate.SceneID, config.MaxMediaUnitsPerScene)
				unit.Queries = nil
				plan.Metrics.DroppedSceneBudget++
			} else if mediaUnits >= config.MaxMediaUnits {
				unit.Status = contract.ProductionUnitDroppedBudget
				unit.SearchStatus = contract.ProductionSearchFailed
				unit.DroppedReason = fmt.Sprintf("dropped by the run budget: %d searched compositions exhausted", config.MaxMediaUnits)
				unit.Queries = nil
				plan.Metrics.DroppedBudget++
			} else {
				if len(unit.Queries) == 0 {
					return nil, fmt.Errorf("semantic production plan: media candidate %q has no query ladder", candidate.ID)
				}
				assetOwner[candidate.AssetKey] = candidate.ID
				sceneMedia[candidate.SceneID]++
				mediaUnits++
				plan.Metrics.MediaUnits++
				plan.Metrics.PlannedQueries += len(unit.Queries)
				// Query intents are emitted by BrainRust. Go preserves their order
				// and never invents a per-identity fallback query from display names.
			}
		} else {
			unit.SearchStatus = contract.ProductionSearchReuse
		}
		if unit.Status == contract.ProductionUnitPlanned || unit.Status == contract.ProductionUnitReuse {
			plan.Metrics.AdmittedUnits++
			admitted[unit.CandidateID] = struct{}{}
		}
		candidateFacts[unit.CandidateID] = unit.FactIDs
		plan.Units = append(plan.Units, unit)
	}

	// Coverage: a canonical fact is covered only when its representing
	// composition survived the budget. A represented-but-dropped fact is
	// deferred with the exact reason instead of being reported as missing data.
	for _, fact := range consolidation.Facts {
		if fact.Representation == nil {
			if strings.TrimSpace(fact.UncoveredReason) == "" {
				return nil, fmt.Errorf("semantic production plan: fact %q is neither represented nor explained", fact.ID)
			}
			plan.Coverage.UncoveredFacts++
			plan.Coverage.Uncovered = append(plan.Coverage.Uncovered, generationcontract.SemanticDeferredFact{FactID: fact.ID, Reason: fact.UncoveredReason})
			continue
		}
		if !slices.Contains(candidateFacts[fact.Representation.CandidateID], fact.ID) {
			return nil, fmt.Errorf("semantic production plan: candidate %q does not declare fact %q", fact.Representation.CandidateID, fact.ID)
		}
		_, ok := admitted[fact.Representation.CandidateID]
		if ok {
			plan.Coverage.CoveredFacts++
			plan.CoveredFacts[fact.ID] = true
			continue
		}
		reason := fmt.Sprintf("representation %q was dropped by the run budget", fact.Representation.CandidateID)
		for _, unit := range plan.Units {
			if unit.CandidateID == fact.Representation.CandidateID && strings.TrimSpace(unit.DroppedReason) != "" {
				reason = unit.DroppedReason
				break
			}
		}
		plan.Coverage.DeferredFacts++
		plan.Coverage.Deferred = append(plan.Coverage.Deferred, generationcontract.SemanticDeferredFact{FactID: fact.ID, Reason: reason})
	}
	plan.Metrics.CoveredFacts = plan.Coverage.CoveredFacts
	plan.Metrics.DeferredFacts = plan.Coverage.DeferredFacts
	plan.Metrics.UncoveredFacts = plan.Coverage.UncoveredFacts

	// Identity admission: an identity image is produced only when one admitted
	// composition searches or reuses its asset.
	byIdentity := make(map[string]*generationcontract.SemanticPlannedIdentity, len(knownIdentities))
	for _, unit := range plan.Units {
		if unit.Status != contract.ProductionUnitPlanned && unit.Status != contract.ProductionUnitReuse {
			continue
		}
		for _, entityID := range unit.EntityIDs {
			identity, ok := knownIdentities[entityID]
			if !ok {
				continue
			}
			planned, exists := byIdentity[entityID]
			if !exists {
				planned = &generationcontract.SemanticPlannedIdentity{ID: identity.ID, Surface: identity.CanonicalSurface, Kind: identity.Kind}
				byIdentity[entityID] = planned
			}
			planned.CandidateIDs = append(planned.CandidateIDs, unit.CandidateID)
			if unit.RequiresMedia {
				planned.Media = true
				if planned.AssetKey == "" {
					planned.AssetKey = unit.AssetKey
				}
			}
		}
	}
	plan.Identity = make([]generationcontract.SemanticPlannedIdentity, 0, len(byIdentity))
	for _, identity := range byIdentity {
		plan.Identity = append(plan.Identity, *identity)
	}
	sort.Slice(plan.Identity, func(i, j int) bool { return plan.Identity[i].ID < plan.Identity[j].ID })
	plan.FactsByCandidate = candidateFacts
	return plan, nil
}

// weakVisualEntityQuery suppresses an image search for an abstract visual
// concept or a bare place name unless the source provides a contextual query
// with multiple grounded components. Those bare terms routinely return
// generic biographies, maps, or unrelated venue pages. Contextual scene
// searches and person identities remain eligible.
func weakVisualEntityQuery(candidate contract.SemanticProductionCandidate, identities map[string]contract.SemanticIdentity) string {
	if candidate.Recipe != "entity_search" || len(candidate.EntityIDs) != 1 {
		return ""
	}
	kind := strings.ToUpper(strings.TrimSpace(identities[candidate.EntityIDs[0]].Kind))
	if kind != "VISUAL_CONCEPT" && kind != "LOCATION" && kind != "PLACE" && kind != "GPE" {
		return ""
	}
	surface := strings.ToLower(strings.TrimSpace(identities[candidate.EntityIDs[0]].CanonicalSurface))
	for _, query := range candidate.Queries {
		if query.Kind == "context_phrase" && strings.TrimSpace(query.Evidence) != "" && len(query.Components) >= 2 {
			return ""
		}
		// A full source sentence naming the identity is source-grounded
		// context, not a bare place query. The scheduler keeps that sentence as
		// its own rung; skipping the unit before the ladder runs discarded a
		// concrete place because only context_phrase was recognized.
		if query.Kind == "source_sentence" && surface != "" &&
			strings.Contains(strings.ToLower(query.Text), surface) {
			return ""
		}
	}
	return fmt.Sprintf("weak_visual_query: %s identity has no source-grounded contextual query", strings.ToLower(kind))
}

// ApplyCallerImageSearches adds explicit, caller-authored image searches to
// the matching semantic scene ladder. These searches are kept in the same
// planner/report path as inferred searches, so an operator can see the exact
// query and its result. A manual query is attached to at most one production
// unit per scene to avoid multiplying provider calls across co-mentioned
// entities.
func ApplyCallerImageSearches(plan *contract.SemanticProductionPlan, searches []mediadomain.SegmentMediaSearch, assignments []mediadomain.SegmentMediaAssignment) int {
	if plan == nil || len(searches) == 0 {
		return 0
	}
	added := 0
	for _, search := range searches {
		if !callerImageSearchAllowed(search) || callerImageSearchLocked(search, assignments) {
			continue
		}
		query := strings.TrimSpace(search.Query)
		if query == "" {
			continue
		}
		matched := make([]int, 0)
		duplicate := false
		late := false
		for index := range plan.Units {
			unit := &plan.Units[index]
			if !unit.RequiresMedia || unit.Status != contract.ProductionUnitPlanned || !unitMatchesScene(unit, search.SegmentID) {
				continue
			}
			if unit.SearchStatus != contract.ProductionSearchPending {
				late = true
				continue
			}
			if semanticQueryPresent(unit.Queries, query) {
				duplicate = true
				break
			}
			matched = append(matched, index)
		}
		if duplicate || len(matched) == 0 {
			if late && !duplicate {
				plan.Metrics.SearchesTooLate++
			}
			continue
		}
		// Give different authored queries independent composition units in
		// the same scene before turning them into fallback rungs on one unit.
		selected := matched[0]
		for _, index := range matched {
			if !unitHasCallerQuery(&plan.Units[index]) {
				selected = index
				break
			}
		}
		unit := &plan.Units[selected]
		unit.Queries = append([]generationcontract.SemanticSearchQuery{{Kind: "context_phrase", Text: query, Origin: "caller_media_plan"}}, unit.Queries...)
		plan.Metrics.PlannedQueries++
		added++
	}
	return added
}

func callerImageSearchAllowed(search mediadomain.SegmentMediaSearch) bool {
	switch search.Slot {
	case mediadomain.SlotSecondaryImage, mediadomain.SlotPortrait, mediadomain.SlotEvidenceOverlay, mediadomain.SlotBackground:
	default:
		return false
	}
	if len(search.Providers) > 0 {
		allowed := false
		for _, provider := range search.Providers {
			if strings.EqualFold(strings.TrimSpace(provider), "internet_images") || strings.EqualFold(strings.TrimSpace(provider), "semantic_production_plan") {
				allowed = true
				break
			}
		}
		if !allowed {
			return false
		}
	}
	if len(search.MediaTypes) > 0 {
		allowed := false
		for _, mediaType := range search.MediaTypes {
			if strings.EqualFold(strings.TrimSpace(mediaType), "image") || strings.EqualFold(strings.TrimSpace(mediaType), "image/*") {
				allowed = true
				break
			}
		}
		if !allowed {
			return false
		}
	}
	return strings.TrimSpace(search.SegmentID) != ""
}

func callerImageSearchLocked(search mediadomain.SegmentMediaSearch, assignments []mediadomain.SegmentMediaAssignment) bool {
	for _, assignment := range assignments {
		if assignment.Locked && assignment.SegmentID == search.SegmentID && assignment.Slot == search.Slot {
			return true
		}
	}
	return false
}

func unitMatchesScene(unit *generationcontract.SemanticProductionUnit, sceneID string) bool {
	if unit == nil || strings.TrimSpace(sceneID) == "" {
		return false
	}
	if unit.SceneID == sceneID || slices.Contains(unit.SceneIDs, sceneID) {
		return true
	}
	return false
}

func semanticQueryPresent(queries []generationcontract.SemanticSearchQuery, query string) bool {
	want := contract.NormalizeIdentitySurface(query)
	for _, existing := range queries {
		if contract.NormalizeIdentitySurface(existing.Text) == want {
			return true
		}
	}
	return false
}

func unitHasCallerQuery(unit *generationcontract.SemanticProductionUnit) bool {
	if unit == nil {
		return false
	}
	for _, query := range unit.Queries {
		if query.Origin == "caller_media_plan" {
			return true
		}
	}
	return false
}
