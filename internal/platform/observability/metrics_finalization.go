package observability

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// FinalJobOwnerDecisionsTotal counts how the final job owner was selected.
// Labels:
//   - owner: "local" | "remote"
//   - reason: "clip_only" | "not_assemblable" | "configured_remote" | "configured_local"
var FinalJobOwnerDecisionsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "final_job_owner_decisions_total",
	Help: "Final job owner decisions by owner and reason.",
}, []string{"owner", "reason"})
