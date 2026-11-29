// semantic_search_runner_test.go — the Runner half of the semantic-search
// batch tests.
//
// The batch planner itself (plan walk, ladder, cache, budget, report) moved to
// scripts/semanticplan with its own tests. What stays here is the seam this
// package still owns: Runner.executeSemanticSearchBatch consuming an injected
// planner and writing the measured report back onto the generate result.
package scriptgeneration

import (
	"context"
	"strings"
	"testing"

	generationcontract "github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contracts/generation"

	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/images/entitycatalog"
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/semanticplan"
	"github.com/Marcuss-ops/PipelineGen/internal/kernel/digest"
	mediadomain "github.com/Marcuss-ops/PipelineGen/internal/kernel/media"
	scriptpkg "github.com/Marcuss-ops/PipelineGen/internal/kernel/script"
)

// runnerSemanticSearchPort is the provider fake: it records the projected
// requests and returns already-certified hits, so the test measures the Runner
// projection rather than provider behaviour.
type runnerSemanticSearchPort struct {
	results map[string][]semanticplan.SemanticAssetHit
	calls   []semanticplan.SemanticAssetSearchRequest
}

func (p *runnerSemanticSearchPort) Search(_ context.Context, req semanticplan.SemanticAssetSearchRequest) (semanticplan.SemanticAssetSearchResponse, error) {
	p.calls = append(p.calls, req)
	hits := append([]semanticplan.SemanticAssetHit(nil), p.results[req.Query]...)
	for i := range hits {
		if digest.IsSHA256(hits[i].SHA256) && hits[i].SemanticStatus == "" {
			hits[i].SemanticStatus = entitycatalog.CandidateSemanticAccepted
			hits[i].VerifierVersion = entitycatalog.CandidateVerifierVersion
			hits[i].SemanticScore = 1
		}
	}
	return semanticplan.SemanticAssetSearchResponse{Hits: hits, Provider: "fake-provider"}, nil
}

func runnerSemanticBatchPlanner(t *testing.T, port semanticplan.SemanticAssetSearchPort) *semanticplan.SemanticSearchBatchPlanner {
	t.Helper()
	planner, err := semanticplan.NewSemanticSearchBatchPlanner(port, semanticplan.SemanticSearchBatchConfig{MaxConcurrency: 1, DisableCache: true})
	if err != nil {
		t.Fatalf("planner build failed: %v", err)
	}
	return planner
}

func runnerSemanticBatchPlan(t *testing.T, queries ...generationcontract.SemanticSearchQuery) *SemanticProductionPlan {
	t.Helper()
	plan, err := BuildSemanticProductionPlan(&SemanticVisualConsolidation{
		Schema: "visual_consolidation.v1",
		ProductionCandidates: []SemanticProductionCandidate{{
			ID:            "vc_0001",
			Recipe:        "entity_search",
			Rank:          1,
			SceneID:       "s01",
			EntityIDs:     []string{"person_01"},
			AssetKey:      "entity:person_01",
			RequiresMedia: len(queries) > 0,
			Queries:       queries,
			Title:         "entity_search vc_0001",
		}},
	}, []SemanticIdentity{{ID: "person_01", CanonicalSurface: "Alberto Stasi", Kind: "PERSON"}}, DefaultSemanticProductionPlanConfig())
	if err != nil {
		t.Fatalf("plan build failed: %v", err)
	}
	return plan
}

// TestSemanticSearchBatchResolvedHitBecomesAnOverlayBinding closes the loop
// between the measured batch and the rendered overlay: the hit's content
// address must survive the batch, and the plan must be able to bind it to the
// scene entity it belongs to.
func TestSemanticSearchBatchResolvedHitBecomesAnOverlayBinding(t *testing.T) {
	exact := generationcontract.SemanticSearchQuery{Kind: "exact_mention", Text: "Alberto Stasi"}
	plan := runnerSemanticBatchPlan(t, exact)
	hash := strings.Repeat("c", 64)
	port := &runnerSemanticSearchPort{results: map[string][]semanticplan.SemanticAssetHit{
		exact.Text: {{
			AssetID: "asset-durable", URL: "https://upload.wikimedia.org/stasi.jpg", SHA256: hash,
			DriveLink: "https://drive.invalid/stasi", MediaType: "image/jpeg", Provider: "wikimedia_commons", Width: 1200, Height: 900,
		}},
	}}
	result := &GenerateResult{
		Scenes: []Scene{{ID: "s01", Annotations: &scriptpkg.SceneAnnotations{PrimaryEntities: []scriptpkg.AnnotatedEntity{{
			Text: "Alberto Stasi", CanonicalName: "Alberto Stasi", Type: "PERSON",
		}}}}},
		SemanticProductionPlan: plan,
	}
	runner := &Runner{semanticSearchPlanner: runnerSemanticBatchPlanner(t, port)}
	runner.executeSemanticSearchBatch(context.Background(), "it", result, false)

	unit := plan.Units[0]
	if unit.ResolvedImage == nil || unit.ResolvedImage.SHA256 != hash || unit.ResolvedImage.Provider != "wikimedia_commons" {
		t.Fatalf("the batch must carry the hit's content address and provider: %+v", unit.ResolvedImage)
	}
	if applied := ApplySemanticResolvedImages(result); applied != 1 {
		t.Fatalf("applied bindings = %d, want 1", applied)
	}
	binding := result.Scenes[0].Annotations.PrimaryEntities[0].Image
	if binding == nil || binding.SHA256 != hash || binding.PreviewURL != "https://upload.wikimedia.org/stasi.jpg" {
		t.Fatalf("overlay binding = %+v, want the resolved plan image", binding)
	}
}

func TestRunnerExecutesTheSemanticSearchBatch(t *testing.T) {
	exact := generationcontract.SemanticSearchQuery{Kind: "exact_mention", Text: "Alberto Stasi"}
	plan := runnerSemanticBatchPlan(t, exact)
	port := &runnerSemanticSearchPort{results: map[string][]semanticplan.SemanticAssetHit{
		exact.Text: {{AssetID: "asset_7", URL: "https://assets.invalid/7.jpg", SHA256: strings.Repeat("7", 64)}},
	}}
	runner := &Runner{semanticSearchPlanner: runnerSemanticBatchPlanner(t, port)}
	result := &GenerateResult{SemanticProductionPlan: plan, SemanticSearchFeedback: plan.SearchFeedback()}
	runner.executeSemanticSearchBatch(context.Background(), "it", result, false)
	if result.SemanticSearchReport == nil || result.SemanticSearchReport.Metrics.Hits != 1 {
		t.Fatalf("the runner must publish the measured report: %+v", result.SemanticSearchReport)
	}
	if result.SemanticSearchFeedback == nil || result.SemanticSearchFeedback.Entries[0].Status != "satisfied" {
		t.Fatalf("the runner must refresh the feedback: %+v", result.SemanticSearchFeedback)
	}
	if len(port.calls) != 1 {
		t.Fatalf("provider calls: %+v", port.calls)
	}

	offline := &GenerateResult{SemanticProductionPlan: plan}
	(&Runner{}).executeSemanticSearchBatch(context.Background(), "it", offline, false)
	if offline.SemanticSearchReport != nil {
		t.Fatal("an unwired planner must leave the result untouched")
	}
}

func TestAdoptSemanticPlannerViewRecordsThePlan(t *testing.T) {
	stasi := generationcontract.SemanticSearchQuery{Kind: "exact_mention", Text: "Alberto Stasi"}
	consolidation := &SemanticVisualConsolidation{
		Schema: "visual_consolidation.v1",
		ProductionCandidates: []SemanticProductionCandidate{{
			ID: "vc_0001", Recipe: "entity_search", Rank: 1, SceneID: "s01",
			EntityIDs: []string{"person_01"}, AssetKey: "entity:person_01",
			RequiresMedia: true, Queries: []generationcontract.SemanticSearchQuery{stasi},
			Title: "entity_search vc_0001",
		}},
	}
	result := &ScriptSemanticResult{
		Identities: []SemanticIdentity{
			{ID: "person_01", CanonicalSurface: "Alberto Stasi", Kind: "PERSON"},
		},
		Consolidation: consolidation,
		Scenes:        map[string]*SemanticCandidateBundle{"s01": {}},
	}
	runner := &Runner{}
	out := &phraseImpactEnrichment{}
	req := GenerateRequest{MediaPlan: mediadomain.MediaPlanSpec{Searches: []mediadomain.SegmentMediaSearch{{
		SegmentID: "s01", Slot: mediadomain.SlotSecondaryImage, Query: "Alberto Stasi trial Milan",
	}}}}
	runner.adoptSemanticPlannerView(out, result, req)
	if out.consolidation != consolidation || out.productionPlan == nil || out.searchFeedback == nil {
		t.Fatalf("the enrichment must carry the planner view: %+v", out)
	}
	if len(out.searchFeedback.Entries) != 1 || out.searchFeedback.Entries[0].ProposalID != "vc_0001" {
		t.Fatalf("feedback must be projected onto the enrichment: %+v", out.searchFeedback)
	}
	if got := out.productionPlan.Units[0].Queries[0].Origin; got != "caller_media_plan" {
		t.Fatalf("caller media search was not carried into the runtime plan: %q", got)
	}
	empty := &phraseImpactEnrichment{}
	(&Runner{}).adoptSemanticPlannerView(empty, nil, GenerateRequest{})
	if empty.productionPlan != nil || empty.consolidation != nil {
		t.Fatalf("an empty batch must not invent a plan: %+v", empty)
	}
}
