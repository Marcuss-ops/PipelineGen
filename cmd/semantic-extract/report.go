package main

import (
	generationcontract "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contracts/generation"
	"strings"

	scriptgen "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts"
)

func buildReport(
	inputPath, mode, language, text string,
	sceneWords int,
	scenes []scriptgen.SemanticSceneInput,
	bundles map[string]*scriptgen.SemanticCandidateBundle,
	identities []scriptgen.SemanticIdentity,
	consolidation *scriptgen.SemanticVisualConsolidation,
	plan *scriptgen.SemanticProductionPlan,
) extractionReport {
	report := extractionReport{
		Schema:     "semantic_cold_extraction.v1",
		Input:      inputReport{Path: inputPath, Mode: mode, Language: language, WordCount: len(strings.Fields(text)), SceneCount: len(scenes), SceneWords: sceneWords},
		Identities: identityReports(identities),
		Scenes:     make([]sceneReport, 0, len(scenes)),
	}
	identityByID := make(map[string]scriptgen.SemanticIdentity, len(identities))
	for _, identity := range identities {
		identityByID[identity.ID] = identity
	}
	if consolidation != nil {
		report.Inventory = inventoryReport{
			EntityMentions:       consolidation.Inventory.EntityMentions,
			UniqueIdentities:     consolidation.Inventory.UniqueIdentities,
			NamedIdentities:      consolidation.Inventory.NamedIdentities,
			Proposals:            consolidation.Inventory.Proposals,
			SearchEntries:        consolidation.Inventory.SearchEntries,
			QueryCandidates:      consolidation.Inventory.Queries,
			ProductionCandidates: len(consolidation.ProductionCandidates),
		}
	}
	planByScene := make(map[string][]generationcontract.SemanticProductionUnit)
	if plan != nil {
		report.Plan = planReport{Schema: plan.Schema, Metrics: planMetricsReport{
			RawCandidates:           plan.Metrics.RawCandidates,
			AdmittedUnits:           plan.Metrics.AdmittedUnits,
			MediaUnits:              plan.Metrics.MediaUnits,
			ReusedAssets:            plan.Metrics.ReusedAssets,
			DroppedBudget:           plan.Metrics.DroppedBudget,
			DroppedSceneBudget:      plan.Metrics.DroppedSceneBudget,
			PlannedQueries:          plan.Metrics.PlannedQueries,
			DuplicateQueriesDropped: plan.Metrics.DuplicateQueriesDrop,
		}}
		for _, unit := range plan.Units {
			planByScene[unit.SceneID] = append(planByScene[unit.SceneID], unit)
			switch unit.Status {
			case scriptgen.ProductionUnitPlanned:
				if unit.RequiresMedia {
					report.Plan.SelectedMediaUnits++
				}
			case scriptgen.ProductionUnitReuse:
				report.Plan.Reused++
			case scriptgen.ProductionUnitDroppedBudget:
				report.Plan.DroppedBudget++
			case scriptgen.ProductionUnitDroppedSceneBudget:
				report.Plan.DroppedSceneBudget++
			}
		}
	}
	seenEngine := false
	for _, input := range scenes {
		bundle := bundles[input.SceneID]
		entry := sceneReport{SceneID: input.SceneID, Text: input.Text}
		if bundle != nil {
			entry.Status = bundle.Status
			if !seenEngine {
				report.Engine = engineReport{SchemaVersion: bundle.SchemaVersion, Fingerprint: bundle.Fingerprint, Analyzers: analyzerReport{
					VisualNER: bundle.Analyzers.VisualNER, SemanticCore: bundle.Analyzers.SemanticCore,
					PhraseImpact: bundle.Analyzers.PhraseImpact, Lexicon: bundle.Analyzers.Lexicon,
				}}
				seenEngine = true
			}
			for _, entity := range bundle.Entities {
				entityType := ""
				if identity, ok := identityByID[entity.IdentityID]; ok {
					entityType = identity.Kind
				}
				entry.Entities = append(entry.Entities, entityReport{ID: entity.ID, Text: entity.Text, Kind: entity.Kind, Type: entityType, Score: entity.Score, Evidence: entity.Evidence, Start: entity.Start, End: entity.End})
			}
			entry.Identities = sceneIdentityReports(bundle.IdentityIDs, identityByID, input.SceneID)
			for _, query := range bundle.ContextualImageQueries {
				entry.ContextualQueries = append(entry.ContextualQueries, contextualReport(query))
			}
			for _, query := range bundle.ComposedImageQueries {
				entry.ComposedQueries = append(entry.ComposedQueries, composedReport(query, input.Text))
			}
			report.Inventory.ContextualQueries += len(bundle.ContextualImageQueries)
			report.Inventory.ComposedQueries += len(bundle.ComposedImageQueries)
		}
		for _, unit := range planByScene[input.SceneID] {
			entry.ProductionUnits = append(entry.ProductionUnits, unitReport{
				CandidateID: unit.CandidateID, Recipe: unit.Recipe, Rank: unit.Rank,
				Priority: unit.Priority,
				Title:    unit.Title, Evidence: unit.Evidence, Status: unit.Status,
				SearchStatus: unit.SearchStatus, RequiresMedia: unit.RequiresMedia,
				RejectionReason: unit.DroppedReason, Queries: plannedQueries(unit.Queries),
			})
		}
		report.Scenes = append(report.Scenes, entry)
	}
	return report
}

// identityReports projects the whole registry in a stable order.
func identityReports(identities []scriptgen.SemanticIdentity) []identityReport {
	out := make([]identityReport, 0, len(identities))
	for _, identity := range identities {
		entry := identityReport{ID: identity.ID, Type: identity.Kind, CanonicalName: identity.CanonicalName, Surface: identity.CanonicalSurface, LinkStatus: identity.LinkStatus, CanonicalID: identity.CanonicalID}
		entry.Mentions = mentionReports(identity.Mentions, "")
		out = append(out, entry)
	}
	return out
}

// sceneIdentityReports narrows the registry to the identities this scene
// references, keeping the mention offsets that fall inside the scene.
func sceneIdentityReports(ids []string, byID map[string]scriptgen.SemanticIdentity, sceneID string) []identityReport {
	out := make([]identityReport, 0, len(ids))
	for _, id := range ids {
		identity, ok := byID[id]
		if !ok {
			continue
		}
		entry := identityReport{ID: identity.ID, Type: identity.Kind, CanonicalName: identity.CanonicalName, Surface: identity.CanonicalSurface, LinkStatus: identity.LinkStatus, CanonicalID: identity.CanonicalID}
		entry.Mentions = mentionReports(identity.Mentions, sceneID)
		out = append(out, entry)
	}
	return out
}

func mentionReports(mentions []scriptgen.SemanticIdentityMention, sceneID string) []identityMentionReport {
	out := make([]identityMentionReport, 0, len(mentions))
	for _, mention := range mentions {
		if sceneID != "" && mention.SceneID != sceneID {
			continue
		}
		out = append(out, identityMentionReport{SceneID: mention.SceneID, Surface: mention.Surface, Start: mention.Start, End: mention.End})
	}
	return out
}

func contextualReport(query scriptgen.SemanticContextualImageQuery) queryReport {
	out := queryReport{ID: query.ID, Query: query.Query, Evidence: query.Evidence}
	for _, component := range query.Components {
		out.Components = append(out.Components, componentReport{Kind: component.Kind, Type: component.ComponentType, Text: component.Text, Start: component.Start, End: component.End})
	}
	return out
}

func composedReport(query scriptgen.SemanticComposedImageQuery, source string) queryReport {
	out := queryReport{ID: query.ID, Query: query.Query}
	if query.Start >= 0 && query.End >= query.Start && query.End <= len(source) {
		out.Evidence = source[query.Start:query.End]
	}
	for _, component := range query.Components {
		out.Components = append(out.Components, componentReport{Kind: component.Kind, Type: component.ComponentType, Text: component.Text, Start: component.Start, End: component.End})
	}
	return out
}

func plannedQueries(queries []generationcontract.SemanticSearchQuery) []queryReport {
	out := make([]queryReport, 0, len(queries))
	for _, query := range queries {
		entry := queryReport{Query: query.Text, Evidence: query.Evidence}
		for _, component := range query.Components {
			entry.Components = append(entry.Components, componentReport{Kind: component.Kind, Type: component.ComponentType, Text: component.Text, Start: component.StartByte, End: component.EndByte})
		}
		out = append(out, entry)
	}
	return out
}
