// Package observability — metrics_admin.go
//
// Admin-console audit failures are a durable-loss signal: the mutation has
// already committed, so the request cannot fail, but the audit trail is now
// incomplete. This counter makes that loss visible instead of silently
// discarding the AuditLogger error.
package observability

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// AdminAuditWriteFailures counts audit entries the admin console could not
// persist, labelled by entity type and action. Any non-zero rate means the
// audit trail is incomplete for committed mutations.
var AdminAuditWriteFailures = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "admin_audit_write_failures_total",
	Help: "Cumulative count of admin-console audit entries that could not be persisted after the mutation completed. Non-zero means the audit trail is incomplete.",
}, []string{"entity_type", "action"})
