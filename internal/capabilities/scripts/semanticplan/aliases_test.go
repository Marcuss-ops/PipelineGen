package semanticplan

import (
	"github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts/contract"
	semanticscript "github.com/Marcuss-ops/PipelineGen/internal/kernel/script/semantic"
)

// Test-only spellings of the wire vocabulary these tests were written against
// while they lived in the scripts root. The root keeps those historical names
// as aliases for in-tree callers; inside semanticplan the canonical source is
// the contract (or the kernel semantic package).
type (
	SemanticConsolidatedFact    = contract.SemanticConsolidatedFact
	SemanticFactRepresentation  = contract.SemanticFactRepresentation
	SemanticIdentity            = contract.SemanticIdentity
	SemanticProductionCandidate = contract.SemanticProductionCandidate
	SemanticProductionPlan      = contract.SemanticProductionPlan
	SemanticSearchAttempt       = contract.SemanticSearchAttempt
	SemanticSearchAttemptResult = contract.SemanticSearchAttemptResult
	SemanticSearchBatchReport   = contract.SemanticSearchBatchReport
	SemanticSearchClass         = contract.SemanticSearchClass
	SemanticSearchOutcome       = contract.SemanticSearchOutcome
	SemanticVisualConsolidation = contract.SemanticVisualConsolidation
)

type (
	ScriptSemanticResult    = semanticscript.ScriptSemanticResult
	SemanticCandidateBundle = semanticscript.SemanticCandidateBundle
)

const (
	ProductionSearchFailed      = contract.ProductionSearchFailed
	ProductionSearchPending     = contract.ProductionSearchPending
	ProductionSearchSatisfied   = contract.ProductionSearchSatisfied
	ProductionUnitDroppedBudget = contract.ProductionUnitDroppedBudget
	ProductionUnitPlanned       = contract.ProductionUnitPlanned
	ProductionUnitReuse         = contract.ProductionUnitReuse
	ProductionUnitSkipped       = contract.ProductionUnitSkipped
	SearchClassEvent            = contract.SearchClassEvent
	SearchClassGeneric          = contract.SearchClassGeneric
	SearchClassLocation         = contract.SearchClassLocation
	SearchClassObject           = contract.SearchClassObject
	SearchClassOrganization     = contract.SearchClassOrganization
	SearchClassPerson           = contract.SearchClassPerson
)

func SearchClassForIdentityKind(kind string) contract.SemanticSearchClass {
	return contract.SearchClassForIdentityKind(kind)
}

func SearchClassFromQuery(query string) contract.SemanticSearchClass {
	return contract.SearchClassFromQuery(query)
}
