package mediapreflight

// Gate is the single preflight report consumed by both the validation API and
// the runner (VS-16). It binds the verdict to the hash of the plan that was
// validated: a plan mutated after the check cannot ride on a stale PASS.
type Gate struct {
	PlanSHA256 string          `json:"plan_sha256"`
	Result     PreflightResult `json:"result"`
}

func NewGate(planSHA256 string, result PreflightResult) Gate {
	return Gate{PlanSHA256: planSHA256, Result: result}
}

// Blocks reports whether GPU fan-out must be refused.
func (g Gate) Blocks() bool { return len(g.Result.Failures) > 0 }

// ValidFor implements the frozen-plan rule: an empty hash is never valid, and
// a different plan revision requires a fresh preflight.
func (g Gate) ValidFor(planSHA256 string) bool {
	return g.PlanSHA256 != "" && g.PlanSHA256 == planSHA256 && !g.Blocks()
}
